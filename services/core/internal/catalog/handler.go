package catalog

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
)

const maxBodyBytes = 1 << 20

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{
		svc: svc,
		log: log,
	}
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req CreateCategoryRequest

	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	c, err := h.svc.CreateCategory(
		r.Context(),
		req.Name,
		req.Slug,
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, NewCategoryResponse(c))
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr *ValidationError

	switch {
	case errors.As(err, &validationErr):
		httpx.WriteError(w, http.StatusUnprocessableEntity, validationErr.Error())

	case errors.Is(err, ErrCategoryTaken):
		httpx.WriteError(w, http.StatusConflict, ErrCategoryTaken.Error())

	default:
		h.log.ErrorContext(r.Context(), "catalog request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
