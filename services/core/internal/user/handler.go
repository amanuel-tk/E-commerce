package user

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
)

type CookieConfig struct {
	Name   string
	Path   string
	Secure bool
}

type Handler struct {
	svc    *Service
	cookie CookieConfig

	log *slog.Logger
}

func NewHandler(svc *Service, cookie CookieConfig, log *slog.Logger) *Handler {
	return &Handler{svc: svc, cookie: cookie, log: log}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if !httpx.DecodeJson(w, r, &req) {
		return
	}
	u, err := h.svc.RegisterUser(r.Context(), RegisterParams{
		Email: req.Email, Username: req.Username,
		Password: req.Password, DisplayName: req.DisplayName,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, NewUserResponse(u))
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {

	var req LoginRequest

	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	session, err := h.svc.Login(
		r.Context(),
		req.Identifier,
		req.Password,
	)

	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.writeSession(w, session)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(h.cookie.Name)

	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "missing refresh token")
		return
	}
	session, err := h.svc.Refresh(r.Context(), cookie.Value)

	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			h.clearRefreshCookie(w)
		}
		h.writeError(w, r, err)
		return
	}
	h.writeSession(w, session)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {

	cookie, err := r.Cookie(h.cookie.Name)

	if err == nil && cookie.Value != "" {

		err = h.svc.Logout(r.Context(), cookie.Value)

		if err != nil {
			h.writeError(w, r, err)
			return
		}
	}
	h.clearRefreshCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, value string, expires time.Time) {

	http.SetCookie(w, &http.Cookie{
		Name:     h.cookie.Name,
		Value:    value,
		Path:     h.cookie.Path,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   h.cookie.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {

	authUser, ok := AuthUserFrom(r.Context())

	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, err := h.svc.GetUser(r.Context(), authUser.ID)

	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewUserResponse(user))
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {

	authUser, ok := AuthUserFrom(r.Context())

	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req UpdateProfileRequest

	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	updatedUser, err := h.svc.UpdateProfile(
		r.Context(),
		authUser.ID,
		UpdateProfileParams{
			Username:    req.Username,
			DisplayName: req.DisplayName,
		},
	)

	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(
		w,
		http.StatusOK,
		NewUserResponse(updatedUser),
	)
}

func (h *Handler) AdminCheck(
	w http.ResponseWriter,
	r *http.Request,
) {

	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "admin access granted",
	})

}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		httpx.WriteError(w, http.StatusUnprocessableEntity, ve.Error())
	case errors.Is(err, ErrEmailTaken), errors.Is(err, ErrUsernameTaken):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid credentials")
	case errors.Is(err, ErrInvalidToken):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid or expired token")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not found")
	default:

		h.log.ErrorContext(r.Context(), "unhandled error", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

func (h *Handler) writeSession(w http.ResponseWriter, session Session) {

	h.setRefreshCookie(w, session.RefreshToken, session.RefreshExpiresAt)
	httpx.WriteJSON(
		w,
		http.StatusOK,
		AuthResponse{
			AccessToken: session.AccessToken,
			TokenType:   "Bearer",
			ExpiresIn:   session.AccessExpiresIn,
			User:        NewUserResponse(session.User),
		},
	)
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {

	http.SetCookie(w, &http.Cookie{
		Name:     h.cookie.Name,
		Value:    "",
		Path:     h.cookie.Path,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookie.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}
