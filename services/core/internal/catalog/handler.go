package catalog

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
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

func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var req CreateProductRequest

	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	if req.PriceMinor == nil {
		h.writeError(w, r, invalid("price_minor", "is required"))
		return
	}

	categoryID, err := uuid.Parse(strings.TrimSpace(req.CategoryID))
	if err != nil {
		h.writeError(w, r, invalid("category_id", "must be a valid UUID"))
		return
	}

	p, err := h.svc.CreateProduct(
		r.Context(),
		CreateProductParams{
			SKU:         req.SKU,
			Name:        req.Name,
			Description: req.Description,
			PriceMinor:  *req.PriceMinor,
			Currency:    req.Currency,
			CategoryID:  categoryID,
			Status:      Status(strings.ToLower(req.Status)),
		},
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, NewProductResponse(p))
}

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.svc.ListCategories(r.Context())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewCategoryListResponse(categories))
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, r, invalid("id", "must be a valid UUID"))
		return
	}

	var req UpdateCategoryRequest

	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	c, err := h.svc.UpdateCategory(r.Context(), id, req.Name, req.Slug)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewCategoryResponse(c))
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr *ValidationError

	switch {
	case errors.As(err, &validationErr):
		httpx.WriteError(w, http.StatusUnprocessableEntity, validationErr.Error())

	case errors.Is(err, ErrCategoryNotFound):
		httpx.WriteError(w, http.StatusUnprocessableEntity, ErrCategoryNotFound.Error())

	case errors.Is(err, ErrSkuTaken):
		httpx.WriteError(w, http.StatusConflict, ErrSkuTaken.Error())

	case errors.Is(err, ErrCategoryTaken):
		httpx.WriteError(w, http.StatusConflict, ErrCategoryTaken.Error())

	default:
		h.log.ErrorContext(r.Context(), "catalog request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
