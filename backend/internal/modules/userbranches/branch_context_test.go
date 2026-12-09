package userbranches

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"logistics/internal/middleware"
	"logistics/internal/modules/locations"
	"logistics/internal/rbac"
)

type assignmentListStub struct{ assignmentStore }

func (assignmentListStub) inReadSnapshot(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

func (assignmentListStub) list(context.Context, string) ([]Assignment, error) {
	return []Assignment{
		{BranchCode: "BRN-000001", IsDefault: true},
		{BranchCode: "BRN-000002"},
		{BranchCode: "BRN-000003"},
	}, nil
}

type detailsStub struct{ LocationPort }

func (detailsStub) BranchAssignmentDetails(context.Context, []string) ([]locations.BranchAssignmentDetails, error) {
	return []locations.BranchAssignmentDetails{
		{Code: "BRN-000001", Timezone: "Asia/Kolkata"},
		{Code: "BRN-000002", Timezone: "Europe/Paris", Active: true},
		{Code: "BRN-000003", Timezone: "Asia/Kolkata", Active: true},
	}, nil
}

func TestBranchContext(t *testing.T) {
	service := NewService(assignmentListStub{}, nil, detailsStub{})
	for _, tt := range []struct {
		name, header, wantCode, wantTimezone string
		status                               int
	}{
		{name: "default falls back to oldest active assignment", wantCode: "BRN-000002", wantTimezone: "Europe/Paris", status: 204},
		{name: "explicit active assignment", header: "BRN-000003", wantCode: "BRN-000003", wantTimezone: "Asia/Kolkata", status: 204},
		{name: "unassigned branch is forbidden even for admin", header: "BRN-999999", status: 403},
		{name: "inactive assignment is forbidden", header: "BRN-000001", status: 403},
		{name: "invalid format", header: "CTY-000001", status: 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := middleware.Branch(service.ResolveActiveBranch)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				branch, ok := middleware.ActiveBranchFromContext(r.Context())
				if !ok || branch.Code != tt.wantCode || branch.Timezone != tt.wantTimezone {
					t.Errorf("unexpected active branch %+v", branch)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			ctx := middleware.WithAuthUser(r.Context(), middleware.AuthUser{Code: "USR-000001", Role: rbac.RoleAdmin})
			if tt.header != "" {
				r.Header.Set(middleware.BranchCodeHeader, tt.header)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r.WithContext(ctx))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}
