package bookings

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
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
	h.respond(w, r, http.StatusOK, h.service.Config(), nil)
}

func (h *Handler) statuses(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Statuses(r.Context(), r.URL.Query().Get("type"))
	h.respond(w, r, http.StatusOK, list, err)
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

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("pageSize"))
	list, meta, err := h.service.ListRequests(r.Context(), ListFilter{
		Status: q.Get("status"), StatusGroup: q.Get("statusGroup"), VehicleType: q.Get("vehicleType"), Q: q.Get("q"), Page: page, PageSize: size,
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

type capture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (c *capture) WriteHeader(status int) { c.status = status; c.ResponseWriter.WriteHeader(status) }
func (c *capture) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	c.body.Write(b)
	return c.ResponseWriter.Write(b)
}

// idempotent replays the first answer to a repeated Idempotency-Key, so a double click cannot repeat a change.
func (h *Handler) idempotent(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		user, ok := middleware.AuthUserFromContext(r.Context())
		if key == "" || !ok {
			next(w, r)
			return
		}
		if len(key) > 200 {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Idempotency-Key must be at most 200 characters")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "body is too large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		sum := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+"\n"), body...))
		hash := hex.EncodeToString(sum[:])
		stored, found, err := h.service.repo.idempotent(r.Context(), user.Code, key)
		if err != nil {
			h.respond(w, r, 0, nil, err)
			return
		}
		if found {
			if stored.Hash != hash {
				response.Error(w, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different request.")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Idempotent-Replayed", "true")
			w.WriteHeader(stored.Status)
			_, _ = w.Write(stored.Body)
			return
		}
		c := &capture{ResponseWriter: w}
		next(c, r)
		if c.status > 0 && c.status < 500 && json.Valid(c.body.Bytes()) {
			if err := h.service.repo.remember(r.Context(), user.Code, user.Username, key, hash, c.status, c.body.Bytes()); err != nil {
				h.logger.WarnContext(r.Context(), "could not store idempotent response", "request_id", chimiddleware.GetReqID(r.Context()))
			}
		}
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
