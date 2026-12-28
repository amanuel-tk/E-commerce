package payment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	svc      HTTPGateway
	log      *slog.Logger
	onResult ResultHandler
}

func NewHandler(svc HTTPGateway, log *slog.Logger, onResult ResultHandler) *Handler {
	return &Handler{svc: svc, log: log, onResult: onResult}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.GetByProviderRef(r.Context(), chi.URLParam(r, "ref"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

func (h *Handler) succeed(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, h.svc.MarkSucceeded, true)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, h.svc.MarkFailed, false)
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request, fn func(context.Context, uuid.UUID) (bool, uuid.UUID, error), succeeded bool) {
	p, err := h.svc.GetByProviderRef(
		r.Context(),
		chi.URLParam(r, "ref"),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	if p.Provider != "fake" {
		httpx.WriteError(w, http.StatusForbidden, "manual transitions are only allowed for fake payments")
		return
	}
	changed, orderID, err := fn(r.Context(), p.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	if orderID != p.OrderID {
		h.writeError(w, r, fmt.Errorf("payment order_id mismatch"))
		return
	}

	if changed && h.onResult != nil {
		if err := h.onResult(r.Context(), orderID, succeeded); err != nil {
			h.writeError(w, r, err)
			return
		}
	}

	p, err = h.svc.GetByProviderRef(r.Context(), p.ProviderRef)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, TransitionResponse{Changed: changed, Payment: toResponse(p)})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "payment not found")

	default:
		h.log.ErrorContext(r.Context(), "unhandled error", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
