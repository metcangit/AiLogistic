package bookings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func TestDispatcherBookingBranchScope(t *testing.T) {
	f := newFixture(t, Config{})
	roles := map[string]middleware.AuthUser{
		"dispatcher": {Code: f.dispatcher, Username: "dispatcher-" + f.tag, Role: rbac.RoleDispatcher},
		"admin":      {Code: f.dispatcher, Username: "admin-" + f.tag, Role: rbac.RoleAdmin},
		"manager":    {Code: f.dispatcher, Username: "manager-" + f.tag, Role: rbac.RoleManager},
		"vendor":     {Code: f.vendors[0], Username: "vendor-" + f.tag, Role: rbac.RoleVendor},
	}
	auth := middleware.Auth(func(_ context.Context, token string) (string, string, string, error) {
		user, ok := roles[token]
		if !ok {
			return "", "", "", errors.New("invalid test token")
		}
		return user.Code, user.Username, user.Role, nil
	})
	router := chi.NewRouter()
	NewHandler(f.svc, slog.New(slog.NewTextHandler(io.Discard, nil)), auth, "").RegisterRoutes(router)

	do := func(who, method, path, key string, body []byte, status int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s as %s: got %d %s; want %d", method, path, who, res.Code, res.Body, status)
		}
		var envelope struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Data
	}
	createBody := func(origin, destination string) []byte {
		t.Helper()
		now := time.Now().UTC()
		raw, err := json.Marshal(CreateRequestInput{
			OriginBranchCode: origin, DestinationBranchCode: destination, CustomerCode: f.customer,
			VehicleTypeCode: f.truck, AppointmentTime: now.Add(24 * time.Hour), DeliveryTime: now.Add(30 * time.Hour),
			BaseRate: rt("42000"), ApprovalMode: ApprovalManual,
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var visible, hidden BookingRequest
	const requests = "/booking-requests"
	const bids = "/booking-bids"
	const createKey = "create-in-assigned-branch"
	localBody := createBody(f.origin, f.dest)
	otherBody := createBody(f.dest, f.origin)
	if err := json.Unmarshal(do("dispatcher", http.MethodPost, requests, createKey, localBody, http.StatusCreated), &visible); err != nil {
		t.Fatal(err)
	}
	do("dispatcher", http.MethodPost, requests, "create-outside-branch", otherBody, http.StatusForbidden)
	if err := json.Unmarshal(do("admin", http.MethodPost, requests, "admin-create", otherBody, http.StatusCreated), &hidden); err != nil {
		t.Fatal(err)
	}

	openPath, hiddenPath := requests+"/"+visible.Code, requests+"/"+hidden.Code
	hiddenBidPath := bids + "/" + f.bidFor(hidden, 0)
	for _, path := range []string{openPath, openPath + "/history", bids + "/" + f.bidFor(visible, 0) + "/responses"} {
		do("dispatcher", http.MethodGet, path, "", nil, http.StatusOK)
	}
	for _, path := range []string{hiddenPath, hiddenPath + "/history", hiddenBidPath, hiddenBidPath + "/responses"} {
		do("dispatcher", http.MethodGet, path, "", nil, http.StatusNotFound)
	}
	for _, path := range []string{hiddenPath + "/cancel", hiddenPath + "/rebroadcast", hiddenBidPath + "/approve"} {
		do("dispatcher", http.MethodPost, path, "outside-branch-"+path, nil, http.StatusNotFound)
	}
	do("vendor", http.MethodGet, hiddenBidPath, "", nil, http.StatusOK)
	do("manager", http.MethodGet, hiddenPath, "", nil, http.StatusOK)

	var list []BookingRequest
	if err := json.Unmarshal(do("dispatcher", http.MethodGet, requests, "", nil, http.StatusOK), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Code != visible.Code {
		t.Fatalf("want only %s in dispatcher list, got %+v", visible.Code, list)
	}
	var summary map[string]int
	if err := json.Unmarshal(do("dispatcher", http.MethodGet, requests+"/summary", "", nil, http.StatusOK), &summary); err != nil {
		t.Fatal(err)
	}
	if summary["ALL"] != 1 || summary[BRPendingBID] != 1 {
		t.Fatalf("dispatcher summary included out-of-scope data: %v", summary)
	}
	var bidList []Bid
	if err := json.Unmarshal(do("dispatcher", http.MethodGet, bids, "", nil, http.StatusOK), &bidList); err != nil {
		t.Fatal(err)
	}
	if len(bidList) != len(visible.Bids) {
		t.Fatal("dispatcher list must include only bids for the assigned origin")
	}
	for _, bid := range bidList {
		if deref(bid.BookingRequestCode) != visible.Code {
			t.Fatalf("out-of-scope bid in list: %s", bid.Code)
		}
	}

	const rebroadcastKey = "rebroadcast-in-assigned-branch"
	do("dispatcher", http.MethodPost, openPath+"/rebroadcast", rebroadcastKey, nil, http.StatusOK)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE branches SET is_active = false WHERE code = $1", f.origin)
	do("dispatcher", http.MethodGet, openPath, "", nil, http.StatusNotFound)
	do("dispatcher", http.MethodPost, openPath+"/rebroadcast", rebroadcastKey, nil, http.StatusNotFound)
	do("dispatcher", http.MethodPost, requests, createKey, localBody, http.StatusForbidden)
	exec("UPDATE branches SET is_active = true WHERE code = $1", f.origin)

	exec("UPDATE booking_requests SET expiry_datetime = now() - interval '1 minute' WHERE code = ANY($1)", []string{visible.Code, hidden.Code})
	var expiry struct {
		Processed []string `json:"processed"`
	}
	if err := json.Unmarshal(do("dispatcher", http.MethodPost, "/internal/jobs/expire", "", nil, http.StatusOK), &expiry); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(expiry.Processed, []string{visible.Code}) || deref(f.reload(hidden.Code).StatusCode) != BRPendingBID {
		t.Fatalf("dispatcher expiry affected out-of-scope requests: %v", expiry.Processed)
	}
	if _, err := f.svc.Expire(t.Context()); err != nil || deref(f.reload(hidden.Code).StatusCode) != BRExpired {
		t.Fatalf("scheduled expiry should still cover every branch: %v", err)
	}

	exec("DELETE FROM user_branches WHERE user_code = $1 AND branch_code = $2", f.dispatcher, f.origin)
	do("dispatcher", http.MethodGet, openPath, "", nil, http.StatusNotFound)
	do("dispatcher", http.MethodPost, openPath+"/rebroadcast", rebroadcastKey, nil, http.StatusNotFound)
	do("dispatcher", http.MethodPost, requests, createKey, localBody, http.StatusForbidden)
	list = nil
	if err := json.Unmarshal(do("dispatcher", http.MethodGet, requests, "", nil, http.StatusOK), &list); err != nil || len(list) != 0 {
		t.Fatalf("dispatcher without assignments should see zero bookings, got %+v, %v", list, err)
	}
}
