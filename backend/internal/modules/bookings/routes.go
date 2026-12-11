package bookings

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
	"logistics/internal/shared/response"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	protected.Get("/config/bid", h.config)
	protected.With(middleware.RequirePermission(rbac.BookingTypesRead)).Get("/booking-types", h.listBookingTypes)
	protected.With(middleware.RequirePermission(rbac.BookingTypesRead)).Get("/booking-config-fields", h.listBookingConfigFields)
	manageTypes := protected.With(middleware.RequirePermission(rbac.BookingTypesManage))
	manageTypes.Post("/booking-types", h.saveBookingType)
	manageTypes.Put("/booking-types/{code}", h.saveBookingType)
	manageTypes.Post("/booking-config-fields", h.saveBookingConfigField)
	manageTypes.Put("/booking-config-fields/{code}", h.saveBookingConfigField)
	manageTypes.Delete("/booking-config-fields/{code}", h.deleteBookingConfigField)
	protected.With(middleware.RequirePermission(rbac.BookingTypesRead)).Get("/bid-expiry-reasons", h.listExpiryReasons)
	manageTypes.Put("/bid-expiry-reasons/{code}", h.updateExpiryReason)
	allocationRules := protected.With(middleware.RequirePermission(rbac.BidAllocationRulesManage))
	allocationRules.Get("/bid-allocation-rules", h.listAllocationRules)
	allocationRules.Get("/bid-allocation-rules/{code}", h.getAllocationRule)
	allocationRules.Post("/bid-allocation-rules", h.saveAllocationRule)
	allocationRules.Put("/bid-allocation-rules/{code}", h.saveAllocationRule)
	allocationRules.Post("/bid-allocation-rules/{code}/deactivate", h.deactivateAllocationRule)
	// Status labels: GET /statuses belongs to the statuses module (statuses:read).

	read := protected.With(middleware.RequirePermission(rbac.BookingsRead))
	read.Get("/booking-requests", h.listRequests)
	read.Get("/booking-requests/summary", h.summary)
	read.Get("/booking-requests/{code}", h.getRequest)
	read.Get("/booking-requests/{code}/history", h.history)
	read.Get("/booking-requests/{code}/allocations", h.listAllocations)

	create := protected.With(middleware.RequirePermission(rbac.BookingsCreate))
	create.Get("/customers", h.customers)
	create.Post("/booking-requests", h.idempotent(h.createRequest, h.checkCreateReplay))
	protected.With(middleware.RequirePermission(rbac.BookingsRebroadcast)).Post("/booking-requests/{code}/rebroadcast", h.idempotent(h.rebroadcast, h.checkRequestReplay))
	protected.With(middleware.RequirePermission(rbac.BookingsUpdate)).Patch("/booking-requests/{code}", h.idempotent(h.updateRequest, h.checkRequestReplay))
	protected.With(middleware.RequirePermission(rbac.BookingsCancel)).Post("/booking-requests/{code}/cancel", h.idempotent(h.cancel, h.checkRequestReplay))
	protected.With(middleware.RequirePermission(rbac.BookingsApprove)).Post("/booking-bids/{code}/approve", h.idempotent(h.approve, h.checkBidReplay))

	assign := protected.With(middleware.RequirePermission(rbac.BookingsApprove))
	assign.Get("/booking-requests/{code}/allocation-carriers", h.directAllocationCarriers)
	assign.Post("/booking-requests/{code}/assign-carrier", h.idempotent(h.assignCarrier, h.checkRequestReplay))

	// Staff see all bids of their requests; a vendor sees only its own (enforced in the service).
	bids := protected.With(anyPermission(rbac.BookingsRead, rbac.BidsReadOwn))
	bids.Get("/booking-bids", h.listBids)
	bids.Get("/booking-bids/{code}", h.getBid)
	bids.Get("/booking-bids/{code}/responses", h.responses)

	vendor := protected.With(middleware.RequirePermission(rbac.BidsRespondOwn))
	vendor.Patch("/booking-bids/{code}/status", h.idempotent(h.updateStatus, h.checkBidReplay))
	vendor.Patch("/booking-bids/{code}/rate", h.idempotent(h.updateRate, h.checkBidReplay))
	vendor.Put("/booking-bids/{code}/vehicle-details", h.idempotent(h.vehicleDetails, h.checkBidReplay))

	r.Method(http.MethodPost, "/internal/jobs/expire", h.internalOnly(h.expire))
}

func anyPermission(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := middleware.AuthUserFromContext(r.Context())
			if !ok {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
				return
			}
			for _, p := range perms {
				if rbac.Can(user.Role, p) {
					next.ServeHTTP(w, r)
					return
				}
			}
			response.Error(w, http.StatusForbidden, "FORBIDDEN", "Forbidden")
		})
	}
}
