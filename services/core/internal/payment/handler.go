package payment

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/go-chi/chi/v5"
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

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "payment not found")
	default:
		h.log.ErrorContext(r.Context(), "unhandled error", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
