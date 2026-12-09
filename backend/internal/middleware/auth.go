package middleware

import (
	"context"
	"net/http"
	"strings"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/response"
)

type AuthUser struct {
	Code     string
	Username string
	Role     string
}

type authUserKey struct{}

func AuthUserFromContext(ctx context.Context) (AuthUser, bool) {
	user, ok := ctx.Value(authUserKey{}).(AuthUser)
	return user, ok
}

func WithAuthUser(ctx context.Context, user AuthUser) context.Context {
	return basemodel.WithActor(context.WithValue(ctx, authUserKey{}, user), user.Username)
}

func Auth(verify func(context.Context, string) (code, username, role string, err error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			headers := r.Header.Values("Authorization")
			if len(headers) == 1 {
				fields := strings.Fields(headers[0])
				if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
					code, username, role, err := verify(r.Context(), fields[1])
					if err == nil {
						user := AuthUser{Code: code, Username: username, Role: role}
						next.ServeHTTP(w, r.WithContext(WithAuthUser(r.Context(), user)))
						return
					}
				}
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		})
	}
}
