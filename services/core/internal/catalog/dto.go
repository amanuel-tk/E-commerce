package catalog

import (
	"time"

	"github.com/google/uuid"
)

type CreateProductRequest struct {
	SKU         string `json:"sku"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceMinor  *int64 `json:"price_minor"`
	Currency    string `json:"currency"`
	CategoryID  string `json:"category_id"`
	Status      string `json:"status"`
}

type UpdateProductRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	PriceMinor  *int64  `json:"price_minor"`
	Currency    *string `json:"currency"`
	CategoryID  *string `json:"category_id"`
	Status      *string `json:"status"`
}

type CreateCategoryRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type UpdateCategoryRequest struct {
	Name *string `json:"name"`
	Slug *string `json:"slug"`
}

type ProductResponse struct {
	ID          string     `json:"id"`
	OwnerID     *uuid.UUID `json:"owner_id"`
	SKU         string     `json:"sku"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	PriceMinor  int64      `json:"price_minor"`
	Currency    string     `json:"currency"`
	CategoryID  string     `json:"category_id"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type ProductListResponse struct {
	Items  []ProductResponse `json:"items"`
	Total  int               `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

type CategoryResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type CategoryListResponse struct {
	Items []CategoryResponse `json:"categories"`
}

func NewCategoryResponse(c Category) CategoryResponse {
	return CategoryResponse{
		ID:   c.ID.String(),
		Name: c.Name,
		Slug: c.Slug,
	}
}

func NewProductResponse(p Product) ProductResponse {
	return ProductResponse{
		ID:          p.ID.String(),
		OwnerID:     p.OwnerID,
		SKU:         p.SKU,
		Name:        p.Name,
		Description: p.Description,
		PriceMinor:  p.PriceMinor,
		Currency:    p.Currency,
		CategoryID:  p.CategoryID.String(),
		Status:      string(p.Status),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

func NewCategoryListResponse(categories []Category) CategoryListResponse {
	items := make([]CategoryResponse, 0, len(categories))

	for _, c := range categories {
		items = append(items, NewCategoryResponse(c))
	}

	return CategoryListResponse{
		Items: items,
	}
}

func NewProductListResponse(page ProductPage) ProductListResponse {
	items := make([]ProductResponse, 0, len(page.Items))

	for _, p := range page.Items {
		items = append(items, NewProductResponse(p))
	}

	return ProductListResponse{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}
}
