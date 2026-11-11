package catalog

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/amanuel-tk/E-commerce/services/core/internal/user"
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

	authUser, ok := user.AuthUserFrom(r.Context())
	if !ok || authUser.ID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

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
			OwnerID:     authUser.ID,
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

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	params, err := listParams(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	page, err := h.svc.ListPublicProducts(r.Context(), params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewProductListResponse(page))
}

func (h *Handler) AdminListProducts(w http.ResponseWriter, r *http.Request) {
	params, err := listParams(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	page, err := h.svc.ListAllProducts(r.Context(), params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewProductListResponse(page))
}

func (h *Handler) ListMyProducts(w http.ResponseWriter, r *http.Request) {
	authUser, ok := user.AuthUserFrom(r.Context())
	if !ok || authUser.ID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	params, err := listParams(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	page, err := h.svc.ListMyProducts(r.Context(), authUser.ID, params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewProductListResponse(page))
}

func listParams(r *http.Request) (ListParams, error) {
	query := r.URL.Query()

	params := ListParams{
		CategorySlug: query.Get("category"),
		Status:       Status(query.Get("status")),
	}

	var err error

	params.Limit, err = intParam(query.Get("limit"), "limit")
	if err != nil {
		return ListParams{}, err
	}

	params.Offset, err = intParam(query.Get("offset"), "offset")
	if err != nil {
		return ListParams{}, err
	}

	return params, nil
}

func intParam(raw, field string) (int, error) {
	if raw == "" {
		return 0, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, invalid(field, "must be a whole number")
	}

	return value, nil
}

func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	authUser, ok := user.AuthUserFrom(r.Context())
	if !ok || authUser.ID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, r, invalid("id", "must be a valid UUID"))
		return
	}

	var req UpdateProductRequest

	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	patch := ProductPatch{
		Name:        req.Name,
		Description: req.Description,
		PriceMinor:  req.PriceMinor,
		Currency:    req.Currency,
	}

	if req.CategoryID != nil {
		categoryID, err := uuid.Parse(
			strings.TrimSpace(*req.CategoryID),
		)
		if err != nil {
			h.writeError(w, r, invalid("category_id", "must be a valid UUID"))
			return
		}
		patch.CategoryID = &categoryID
	}

	if req.Status != nil {
		status := Status(*req.Status)
		patch.Status = &status
	}

	isAdmin := false

	for _, role := range authUser.Roles {
		if role == user.RoleAdmin {
			isAdmin = true
			break
		}
	}

	p, err := h.svc.UpdateProduct(r.Context(), id, authUser.ID, isAdmin, patch)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewProductResponse(p))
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

	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not found")

	default:
		h.log.ErrorContext(r.Context(), "catalog request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
