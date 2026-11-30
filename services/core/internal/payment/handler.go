package payment

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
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
	h.transition(w, r, h.svc.MarkSucceeded)
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request, fn func(context.Context, uuid.UUID) (bool, error)) {
	p, err := h.svc.GetByProviderRef(r.Context(), chi.URLParam(r, "ref"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	changed, err := fn(r.Context(), p.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	// Read again so the answer shows the real final status.
	p, err = h.svc.GetByProviderRef(r.Context(), p.ProviderRef)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, TransitionResponse{Changed: changed, Payment: toResponse(p)})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, h.svc.MarkFailed)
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
