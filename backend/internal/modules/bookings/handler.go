package bookings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/response"
)

type Handler struct {
	service        *Service
	logger         *slog.Logger
	authenticate   func(http.Handler) http.Handler
	internalSecret string
}

func NewHandler(service *Service, logger *slog.Logger, authenticate func(http.Handler) http.Handler, internalSecret string) *Handler {
	return &Handler{service: service, logger: logger, authenticate: authenticate, internalSecret: internalSecret}
}

// ---- lookups ----

func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Config(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) customers(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Customers(r.Context())
	h.respond(w, r, http.StatusOK, list, err)
}

// ---- requests ----

func (h *Handler) createRequest(w http.ResponseWriter, r *http.Request) {
	in, err := decode[CreateRequestInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.CreateRequest(r.Context(), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) updateRequest(w http.ResponseWriter, r *http.Request) {
	in, err := decode[UpdateRequestInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateRequest(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("pageSize"))
	list, meta, err := h.service.ListRequests(r.Context(), ListFilter{
		Status: q.Get("status"), StatusGroup: q.Get("statusGroup"), VehicleTypeCode: q.Get("vehicleTypeCode"),
		OriginBranchCode: q.Get("originBranchCode"), DestinationBranchCode: q.Get("destinationBranchCode"),
		BookingTypeCode: q.Get("bookingTypeCode"), Customer: strings.TrimSpace(q.Get("customer")),
		PickupFrom: q.Get("pickupFrom"), PickupTo: q.Get("pickupTo"),
		Q: q.Get("q"), Page: page, PageSize: size,
	})
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	response.JSONWithMeta(w, http.StatusOK, list, meta)
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Summary(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) getRequest(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.GetRequest(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.History(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) directAllocationCarriers(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.DirectAllocationCarriers(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) assignCarrier(w http.ResponseWriter, r *http.Request) {
	in, err := decode[AssignCarrierInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.AssignCarrier(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) rebroadcast(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Rebroadcast(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	in, err := decodeOptional[RemarksInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.Cancel(r.Context(), chi.URLParam(r, "code"), in.Remarks)
	h.respond(w, r, http.StatusOK, out, err)
}

// ---- bids ----

func (h *Handler) listBids(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.service.ListBids(r.Context(), q.Get("bookingRequestCode"), q.Get("status"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) getBid(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.GetBid(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) responses(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Responses(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	in, err := decode[StatusInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.Accept(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) updateRate(w http.ResponseWriter, r *http.Request) {
	in, err := decode[RateInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateRate(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	in, err := decodeOptional[RemarksInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.Approve(r.Context(), chi.URLParam(r, "code"), in.Remarks)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) vehicleDetails(w http.ResponseWriter, r *http.Request) {
	in, err := decode[VehicleDetailsInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.SubmitVehicleDetails(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

// ---- operations ----

func (h *Handler) expire(w http.ResponseWriter, r *http.Request) {
	processed, err := h.service.Expire(r.Context())
	if processed == nil {
		processed = []string{}
	}
	h.respond(w, r, http.StatusOK, map[string]any{"processed": processed}, err)
}

// internalOnly lets a scheduler call with X-Internal-Secret, or signed-in staff with bookings:run_jobs
// (the dispatcher's "Run expiry job now" button in the demo).
func (h *Handler) internalOnly(next http.HandlerFunc) http.Handler {
	staffOnly := h.authenticate(middleware.RequirePermission(rbac.BookingsRunJobs)(next))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Internal-Secret")
		if h.internalSecret != "" && got != "" {
			if subtle.ConstantTimeCompare([]byte(got), []byte(h.internalSecret)) == 1 {
				next(w, r)
				return
			}
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
			return
		}
		staffOnly.ServeHTTP(w, r)
	})
}

// ---- idempotency ----

func (h *Handler) checkCreateReplay(r *http.Request, body []byte) error {
	var input struct {
		OriginBranchCode string `json:"originBranchCode"`
	}
	if json.Unmarshal(body, &input) != nil || !codes.Validate(codes.BRN, input.OriginBranchCode) {
		return nil // Malformed inputs only have a validation response to replay.
	}
	return h.service.checkCreateOrigin(r.Context(), input.OriginBranchCode, false)
}

func (h *Handler) checkRequestReplay(r *http.Request, _ []byte) error {
	_, err := h.service.visibleRequest(r.Context(), chi.URLParam(r, "code"))
	return err
}

func (h *Handler) checkBidReplay(r *http.Request, _ []byte) error {
	_, err := h.service.visibleBid(r.Context(), chi.URLParam(r, "code"))
	return err
}

type capture struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *capture) Header() http.Header { return c.header }
func (c *capture) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *capture) Write(b []byte) (int, error) {
	c.WriteHeader(http.StatusOK)
	return c.body.Write(b)
}

// idempotent buffers the response until the booking change and replay record are committed.
func (h *Handler) idempotent(next http.HandlerFunc, checkReplay func(*http.Request, []byte) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := middleware.AuthUserFromContext(r.Context())
		if !ok {
			h.respond(w, r, 0, nil, apperrors.ErrUnauthorized)
			return
		}
		keys := r.Header.Values("Idempotency-Key")
		if len(keys) != 1 || strings.TrimSpace(keys[0]) == "" || len(keys[0]) > 200 {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Provide one Idempotency-Key of at most 200 bytes.")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "body is too large")
			return
		}
		sum := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+"\n"), body...))
		validateReplay := func(ctx context.Context) error {
			if checkReplay != nil && (user.Role == rbac.RoleDispatcher || user.Role == rbac.RoleVendor) {
				return checkReplay(r.WithContext(ctx), body)
			}
			return nil
		}
		result, replayed, err := h.service.runIdempotent(r.Context(), user, keys[0], hex.EncodeToString(sum[:]), validateReplay,
			func(ctx context.Context) storedResponse {
				c := &capture{header: make(http.Header)}
				action := r.WithContext(ctx)
				action.Body = io.NopCloser(bytes.NewReader(body))
				next(c, action)
				return storedResponse{Status: c.status, Body: c.body.Bytes()}
			})
		if err != nil {
			h.respond(w, r, 0, nil, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if replayed {
			w.Header().Set("Idempotent-Replayed", "true")
		}
		w.WriteHeader(result.Status)
		_, _ = w.Write(result.Body)
	}
}

// ---- plumbing ----

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, success int, data any, err error) {
	if err == nil {
		response.JSON(w, success, data)
		return
	}
	if e, ok := asBookingError(err); ok {
		if e.Details != nil {
			response.ErrorWithDetails(w, e.Status, e.Code, e.Message, e.Details)
		} else {
			response.Error(w, e.Status, e.Code, e.Message)
		}
		return
	}
	status, code := apperrors.HTTP(err)
	message := http.StatusText(status)
	type public interface{ Unwrap() error }
	var p public
	if status != http.StatusInternalServerError && errors.As(err, &p) {
		message = err.Error()
	}
	if status == http.StatusInternalServerError {
		h.logger.ErrorContext(r.Context(), "bookings request failed", "request_id", chimiddleware.GetReqID(r.Context()), "error", err)
		message = "Internal server error"
	}
	response.Error(w, status, code, message)
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var input *T
	var zero T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		return zero, validation("Body must be one JSON object with the supported fields.", nil)
	}
	return *input, nil
}

// decodeOptional accepts an empty body as the zero value (remarks are optional).
func decodeOptional[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	var zero T
	if err != nil {
		return zero, validation("Body is too large.", nil)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return zero, nil
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return decode[T](w, r)
}
