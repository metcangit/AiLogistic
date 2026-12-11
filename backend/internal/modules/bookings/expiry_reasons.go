package bookings

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"logistics/internal/shared/basemodel"
)

// Reason codes the booking flow records when a request or an offer closes without a booking
// (rows of bid_expiry_reasons, migration 000023).
const (
	ReasonNoVendorAccepted   = "NO_VENDOR_ACCEPTED"
	ReasonDeadlinePassed     = "DEADLINE_PASSED"
	ReasonRequestCancelled   = "REQUEST_CANCELLED"
	ReasonNoCapacity         = "NO_CAPACITY"
	ReasonVehicleDetailsMiss = "VEHICLE_DETAILS_NOT_SUBMITTED"
)

// ExpiryReason is one row of the bid_expiry_reasons master table.
type ExpiryReason struct {
	basemodel.Model
	Name        *string `json:"name"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"isActive"`
}

type ExpiryReasonInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"isActive"`
}

const expiryReasonColumns = `id::text, code, name, description, is_active, created_by, updated_by, created_at, updated_at`

func scanExpiryReason(row pgx.Row) (ExpiryReason, error) {
	var x ExpiryReason
	if err := row.Scan(&x.ID, &x.Code, &x.Name, &x.Description, &x.IsActive, &x.CreatedBy, &x.UpdatedBy, &x.CreatedAt, &x.UpdatedAt); err != nil {
		return ExpiryReason{}, fmt.Errorf("scan expiry reason: %w", err)
	}
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

func (s *Service) ListExpiryReasons(ctx context.Context) ([]ExpiryReason, error) {
	rows, err := s.repo.db(ctx).Query(ctx, "SELECT "+expiryReasonColumns+" FROM bid_expiry_reasons ORDER BY name, code")
	if err != nil {
		return nil, fmt.Errorf("list expiry reasons: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ExpiryReason, error) { return scanExpiryReason(row) })
}

// UpdateExpiryReason rewords a reason or switches it on or off. Reasons cannot be added or deleted:
// the booking flow records them by code.
func (s *Service) UpdateExpiryReason(ctx context.Context, code string, in ExpiryReasonInput) (ExpiryReason, error) {
	fields := map[string]any{}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > 100 {
			fields["name"] = "must be between 1 and 100 characters"
		}
		in.Name = &n
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > 500 {
			fields["description"] = "must be at most 500 characters"
		}
		in.Description = &d
	}
	if in.Name == nil && in.Description == nil && in.IsActive == nil {
		fields["name"] = "give a name, description or isActive"
	}
	if len(fields) > 0 {
		return ExpiryReason{}, validation("Some fields need attention.", fields)
	}
	out, err := scanExpiryReason(s.repo.db(ctx).QueryRow(ctx, `
		UPDATE bid_expiry_reasons SET name = COALESCE($2, name), description = CASE WHEN $3::text IS NULL THEN description ELSE NULLIF($3::text, '') END,
			is_active = COALESCE($4, is_active), updated_by = NULLIF($5, ''), updated_at = statement_timestamp()
		WHERE code = $1 RETURNING `+expiryReasonColumns, code, in.Name, in.Description, in.IsActive, basemodel.Actor(ctx)))
	if isNoRows(err) {
		return ExpiryReason{}, errNotFound
	}
	return out, err
}

// reason returns the code and name of a switched-on reason, or nil and "" when it is switched off.
func (s *Service) reason(ctx context.Context, code string) (*string, string) {
	var name string
	err := s.repo.db(ctx).QueryRow(ctx, "SELECT name FROM bid_expiry_reasons WHERE code = $1 AND is_active", code).Scan(&name)
	if err != nil {
		return nil, ""
	}
	return &code, name
}

// withReason adds "Reason: <name>." to a history line when the reason is recorded.
func withReason(text, name string) string {
	if name == "" {
		return text
	}
	return strings.TrimRight(text, ".") + ". Reason: " + name + "."
}

func (h *Handler) listExpiryReasons(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.ListExpiryReasons(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) updateExpiryReason(w http.ResponseWriter, r *http.Request) {
	in, err := decode[ExpiryReasonInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateExpiryReason(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}
