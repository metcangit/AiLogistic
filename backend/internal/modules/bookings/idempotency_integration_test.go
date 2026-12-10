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
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func TestBookingWriteAtomicIdempotency(t *testing.T) {
	f := newFixture(t, Config{})
	auth := middleware.Auth(func(_ context.Context, token string) (string, string, string, error) {
		switch token {
		case "dispatcher":
			return f.dispatcher, "dispatcher-" + f.tag, rbac.RoleDispatcher, nil
		case "vendor":
			return f.vendors[0], "vendor-" + f.tag, rbac.RoleVendor, nil
		default:
			return "", "", "", errors.New("invalid test token")
		}
	})
	router := chi.NewRouter()
	h := NewHandler(f.svc, slog.New(slog.NewTextHandler(io.Discard, nil)), auth, "")
	h.RegisterRoutes(router)

	call := func(who, method, path, key string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	parallelWrites := func(who, method, path, key string, body []byte, wantStatus int) []byte {
		t.Helper()
		const attempts = 8
		start := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, attempts)
		for range attempts {
			go func() {
				<-start
				results <- call(who, method, path, key, body)
			}()
		}
		close(start)
		var response []byte
		replays := 0
		for range attempts {
			rec := <-results
			if rec.Code != wantStatus {
				t.Fatalf("parallel %s %s: got %d %s, want %d", method, path, rec.Code, rec.Body, wantStatus)
			}
			if response == nil {
				response = rec.Body.Bytes()
			} else if !bytes.Equal(rec.Body.Bytes(), response) {
				t.Fatalf("parallel responses differ: %s and %s", rec.Body, response)
			}
			if rec.Header().Get("Idempotent-Replayed") == "true" {
				replays++
			}
		}
		if replays != attempts-1 {
			t.Fatalf("got %d replays, want %d", replays, attempts-1)
		}
		return response
	}

	now := time.Now().UTC()
	body, err := json.Marshal(CreateRequestInput{
		OriginBranchCode: f.origin, DestinationBranchCode: f.dest, CustomerCode: f.customer, VehicleTypeCode: f.truck,
		AppointmentTime: now.Add(24 * time.Hour), DeliveryTime: now.Add(30 * time.Hour),
		BaseRate: rt("42000"), ApprovalMode: ApprovalManual,
	})
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		Data BookingRequest `json:"data"`
	}
	if err := json.Unmarshal(parallelWrites("dispatcher", http.MethodPost, "/booking-requests",
		"parallel-create", body, http.StatusCreated), &created); err != nil {
		t.Fatal(err)
	}
	assertRequestCount := func(want int) {
		t.Helper()
		var count int
		err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM booking_requests WHERE origin_branch_code = $1", f.origin).Scan(&count)
		if err != nil || count != want {
			t.Fatalf("booking requests from the fixture origin: %d, error %v, want %d", count, err, want)
		}
	}
	assertRequestCount(1)

	bidCode := f.bidFor(created.Data, 0)
	bidPath := "/booking-bids/" + bidCode
	rec := call("vendor", http.MethodPatch, bidPath+"/status", "accept", []byte(`{"status":"ACCEPTED","rate":"41000.00"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("initial accept: %d %s", rec.Code, rec.Body)
	}
	parallelWrites("vendor", http.MethodPatch, bidPath+"/rate", "parallel-rate", []byte(`{"rate":"39000.00"}`), http.StatusOK)
	responses, err := f.svc.Responses(f.vendor(0), bidCode)
	if err != nil || len(responses) != 2 {
		t.Fatalf("one acceptance and one rate update expected, got %d responses, error %v", len(responses), err)
	}

	fail := true
	router.With(auth).Post("/write-probe", h.idempotent(func(w http.ResponseWriter, r *http.Request) {
		if !fail {
			h.createRequest(w, r)
			return
		}
		input, err := decode[CreateRequestInput](w, r)
		if err == nil {
			_, err = f.svc.CreateRequest(r.Context(), input)
		}
		if err != nil {
			t.Errorf("write probe failed before the simulated response failure: %v", err)
		}
		h.respond(w, r, 0, nil, errors.New("simulated response failure"))
	}, nil))

	rec = call("dispatcher", http.MethodPost, "/write-probe", "retry-after-failure", body)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("failed response: %d %s", rec.Code, rec.Body)
	}
	assertRequestCount(1)
	fail = false
	rec = call("dispatcher", http.MethodPost, "/write-probe", "retry-after-failure", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("retry after rollback: %d %s", rec.Code, rec.Body)
	}
	assertRequestCount(2)
}
