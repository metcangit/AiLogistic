package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"logistics/internal/middleware"
	"logistics/internal/ratelimit"
	"logistics/internal/shared/emailaddr"
	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/response"
)

type Handler struct {
	service      *Service
	logger       *slog.Logger
	cookieSecure bool
	cookieMaxAge int
	loginLimiter ratelimit.Limiter
}

func NewHandler(service *Service, logger *slog.Logger, cookieSecure bool, loginLimiter ratelimit.Limiter) *Handler {
	return &Handler{
		service: service, logger: logger, cookieSecure: cookieSecure,
		cookieMaxAge: max(1, int(service.refreshTTL/time.Second)),
		loginLimiter: loginLimiter,
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		response.Error(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
		return
	}
	var input *LoginInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Body must be a JSON object with email and password")
		return
	}
	email := emailaddr.Normalize(input.Email)
	if allowed, wait := h.loginLimiter.Allow(clientIP(r.RemoteAddr) + "\x00" + email); !allowed {
		seconds := max(1, int((wait+time.Second-1)/time.Second))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		response.Error(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts")
		return
	}

	result, err := h.service.Login(r.Context(), *input)
	switch {
	case errors.Is(err, apperrors.ErrUnauthorized):
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid email or password")
		return
	case errors.Is(err, apperrors.ErrValidation):
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	case err != nil:
		h.internalError(w, r)
		return
	}

	h.writeSessionCookies(w, result.RefreshToken, h.cookieMaxAge)
	response.JSON(w, http.StatusOK, result)
}

func clientIP(remoteAddr string) string {
	host := remoteAddr
	if ip, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = ip
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String()
	}
	return host
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	result, err := h.service.Refresh(r.Context(), refreshCookie(r))
	switch {
	case errors.Is(err, apperrors.ErrUnauthorized):
		h.writeSessionCookies(w, "", -1)
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
	case err != nil:
		h.internalError(w, r)
	default:
		h.writeSessionCookies(w, result.RefreshToken, h.cookieMaxAge)
		response.JSON(w, http.StatusOK, result)
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.service.Logout(r.Context(), refreshCookie(r)); err != nil {
		h.internalError(w, r)
		return
	}
	h.writeSessionCookies(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	err := h.service.LogoutAll(r.Context(), user.Code)
	switch {
	case errors.Is(err, apperrors.ErrUnauthorized):
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
	case err != nil:
		h.internalError(w, r)
	default:
		h.writeSessionCookies(w, "", -1)
		w.WriteHeader(http.StatusNoContent)
	}
}

func refreshCookie(r *http.Request) string {
	cookies := r.CookiesNamed("refresh_token")
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

func (h *Handler) writeSessionCookies(w http.ResponseWriter, refreshToken string, maxAge int) {
	hint := "1"
	if maxAge < 0 {
		hint = ""
	}
	http.SetCookie(w, &http.Cookie{
		Name: "refresh_token", Value: refreshToken, Path: "/api/v1/auth",
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	})
	http.SetCookie(w, &http.Cookie{
		Name: "session_hint", Value: hint, Path: "/",
		Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	result, err := h.service.Me(r.Context(), user.Code)
	switch {
	case errors.Is(err, apperrors.ErrUnauthorized):
		w.Header().Set("WWW-Authenticate", "Bearer")
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
	case err != nil:
		h.internalError(w, r)
	default:
		response.JSON(w, http.StatusOK, result)
	}
}

func (h *Handler) internalError(w http.ResponseWriter, r *http.Request) {
	h.logger.ErrorContext(r.Context(), "auth request failed", "request_id", chimiddleware.GetReqID(r.Context()))
	response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
}
