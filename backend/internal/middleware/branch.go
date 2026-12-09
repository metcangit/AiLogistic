package middleware

import (
	"context"
	"errors"
	"net/http"

	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/response"
)

const BranchCodeHeader = "X-Branch-Code"

type ActiveBranch struct {
	Code     string
	Timezone string
}

type activeBranchKey struct{}

func ActiveBranchFromContext(ctx context.Context) (ActiveBranch, bool) {
	branch, ok := ctx.Value(activeBranchKey{}).(ActiveBranch)
	return branch, ok
}

func Branch(resolve func(context.Context, string, string) (code, timezone string, err error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := AuthUserFromContext(r.Context())
			if !ok {
				w.Header().Set("WWW-Authenticate", "Bearer")
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
				return
			}
			var requested string
			headers := r.Header.Values(BranchCodeHeader)
			if len(headers) != 0 {
				if len(headers) != 1 || !codes.Validate(codes.BRN, headers[0]) {
					response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "X-Branch-Code must be a branch code")
					return
				}
				requested = headers[0]
			}
			code, timezone, err := resolve(r.Context(), user.Code, requested)
			switch {
			case errors.Is(err, apperrors.ErrForbidden), err == nil && requested != "" && code != requested:
				response.Error(w, http.StatusForbidden, "FORBIDDEN", "Branch is not assigned or active")
			case err != nil:
				response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
			default:
				if code != "" {
					r = r.WithContext(context.WithValue(r.Context(), activeBranchKey{}, ActiveBranch{Code: code, Timezone: timezone}))
				}
				next.ServeHTTP(w, r)
			}
		})
	}
}
