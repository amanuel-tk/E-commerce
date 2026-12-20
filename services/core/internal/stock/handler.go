package stock

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/amanuel-tk/E-commerce/services/core/internal/user"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func actorFrom(r *http.Request) (Actor, bool) {
	au, ok := user.AuthUserFrom(r.Context())
	if !ok || au.ID == uuid.Nil {
		return Actor{}, false
	}
	a := Actor{ID: au.ID}
	for _, role := range au.Roles {
		if role == user.RoleAdmin {
			a.IsAdmin = true
			break
		}
	}
	return a, true
}

func (h *Handler) SetStock(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	productID, err := uuid.Parse(chi.URLParam(r, "product_id"))
	if err != nil || productID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "product_id must be a valid nonzero UUID")
		return
	}

	var req SetStockRequest
	if !httpx.DecodeJson(w, r, &req) {
		return
	}
	if req.OnHand == nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "on_hand is required")
		return
	}

	level, err := h.svc.SetStock(r.Context(), actor, productID, *req.OnHand)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewStockResponse(level))
}

func (h *Handler) GetStock(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	productID, err := uuid.Parse(chi.URLParam(r, "product_id"))
	if err != nil || productID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "product_id must be a valid nonzero UUID")
		return
	}

	level, err := h.svc.GetStock(r.Context(), actor, productID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewStockResponse(level))
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())

	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not found")

	case errors.Is(err, ErrStockTooLow):
		httpx.WriteError(w, http.StatusConflict, err.Error())

	case errors.Is(err, ErrUnavailable):
		h.log.ErrorContext(r.Context(), "inventory unavailable", "err", err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "inventory service unavailable")

	case errors.Is(err, ErrTimeout):
		h.log.ErrorContext(r.Context(), "inventory timeout", "err", err)
		httpx.WriteError(w, http.StatusGatewayTimeout, "inventory service timeout")

	default:
		h.log.ErrorContext(r.Context(), "stock request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
