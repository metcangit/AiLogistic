package middleware

import (
	"net/http"
	"slices"

	"logistics/internal/shared/response"
)

// ProtectBrowserWrites rejects cross-origin browser mutations before they can use cookies.
func ProtectBrowserWrites(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			origins := r.Header.Values("Origin")
			site := r.Header.Get("Sec-Fetch-Site")
			if len(origins) == 0 && (site == "" || site == "same-origin" || site == "none") {
				next.ServeHTTP(w, r)
				return
			}
			scheme := "http"
			if r.TLS != nil {
				scheme = "https"
			}
			if len(origins) == 1 && (origins[0] == scheme+"://"+r.Host || slices.Contains(allowedOrigins, origins[0])) {
				next.ServeHTTP(w, r)
				return
			}
			response.Error(w, http.StatusForbidden, "FORBIDDEN", "Origin is not allowed")
		})
	}
}
