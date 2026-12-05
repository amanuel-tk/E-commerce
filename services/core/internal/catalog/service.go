package catalog

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

type ProductStore interface {
	CreateProduct(ctx context.Context, p *Product) error
	CreateCategory(ctx context.Context, c *Category) error
	ListCategories(ctx context.Context) ([]Category, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, name, slug *string) (Category, error)
	ListProducts(ctx context.Context, filter ListFilter) ([]Product, int, error)
	UpdateProduct(ctx context.Context, id uuid.UUID, actorID uuid.UUID, isAdmin bool, patch ProductPatch) (Product, error)
	GetProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]Product, error)
}

type Service struct {
	products ProductStore
}

func NewService(products ProductStore) *Service {
	return &Service{

		products: products,
	}
}

type CreateProductParams struct {
	OwnerID     uuid.UUID
	SKU         string
	Name        string
	Description string
	PriceMinor  int64
	Currency    string
	CategoryID  uuid.UUID
	Status      Status
}

const maxPriceMinor int64 = 100_000_000_000
const maxIDsPerLookup = 100

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var skuRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{1,63}$`)

type ListParams struct {
	CategorySlug string
	Status       Status
	Limit        int
	Offset       int
}

const (
	defaultLimit = 20
	maxLimit     = 50
)

func (s *Service) CreateCategory(ctx context.Context, name string, slug string) (Category, error) {
	name = strings.TrimSpace(name)

	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return Category{}, invalid("name", "must be 1-100 characters")
	}

	slug = strings.ToLower(strings.TrimSpace(slug))

	if len(slug) > 100 || !slugRe.MatchString(slug) {
		return Category{}, invalid("slug", "must be 1-100 characters using letters, digits and single separating dashes")
	}

	c := Category{Name: name, Slug: slug}

	if err := s.products.CreateCategory(ctx, &c); err != nil {
		return Category{}, err
	}

	return c, nil
}

func (s *Service) CreateProduct(ctx context.Context, params CreateProductParams) (Product, error) {
	if params.OwnerID == uuid.Nil {
		return Product{}, invalid("owner_id", "is required")
	}
	sku := strings.ToUpper(strings.TrimSpace(params.SKU))

	if !skuRe.MatchString(sku) {
		return Product{}, invalid("sku", "must be 2-64 characters using letters, digits, dots, dashes or underscores; must start with a letter or digit")
	}

	name := strings.TrimSpace(params.Name)

	if n := utf8.RuneCountInString(name); n < 1 || n > 200 {
		return Product{}, invalid("name", "must be 1-200 characters")
	}

	description := strings.TrimSpace(params.Description)

	if utf8.RuneCountInString(description) > 5000 {
		return Product{}, invalid("description", "must not exceed 5000 characters")
	}

	if params.PriceMinor < 0 || params.PriceMinor > maxPriceMinor {
		return Product{}, invalid("price_minor", "must be between 0 and 100000000000")
	}

	currency := strings.ToUpper(strings.TrimSpace(params.Currency))

	switch currency {
	case "ETB", "USD":

	default:
		return Product{}, invalid("currency", "must be ETB or USD")
	}

	if params.CategoryID == uuid.Nil {
		return Product{}, invalid("category_id", "must not be an empty UUID")
	}

	status := params.Status

	if status == "" {
		status = StatusDraft
	}

	if !status.Valid() {
		return Product{}, invalid("status", "must be draft, active or archived")
	}

	p := Product{
		OwnerID:     &params.OwnerID,
		SKU:         sku,
		Name:        name,
		Description: description,
		PriceMinor:  params.PriceMinor,
		Currency:    currency,
		CategoryID:  params.CategoryID,
		Status:      status,
	}

	if err := s.products.CreateProduct(ctx, &p); err != nil {
		return Product{}, err
	}

	return p, nil
}

func (s *Service) ListCategories(ctx context.Context) ([]Category, error) {
	return s.products.ListCategories(ctx)
}

func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, name, slug *string) (Category, error) {
	if id == uuid.Nil {
		return Category{}, invalid("id", "must not be an empty UUID")
	}

	if name == nil && slug == nil {
		return Category{}, invalid("body", "provide at least one field to update")
	}

	var normalizedName, normalizedSlug *string

	if name != nil {
		value := strings.TrimSpace(*name)

		if n := utf8.RuneCountInString(value); n < 1 || n > 100 {
			return Category{}, invalid("name", "must be 1-100 characters")
		}

		normalizedName = &value
	}

	if slug != nil {
		value := strings.ToLower(strings.TrimSpace(*slug))

		if len(value) > 100 || !slugRe.MatchString(value) {
			return Category{}, invalid("slug", "must be 1-100 characters using letters, digits and single separating dashes")
		}

		normalizedSlug = &value
	}

	return s.products.UpdateCategory(ctx, id, normalizedName, normalizedSlug)
}

func (s *Service) ListPublicProducts(ctx context.Context, params ListParams) (ProductPage, error) {

	params.Status = StatusActive
	return s.listProducts(ctx, params, nil)
}

func (s *Service) ListAllProducts(ctx context.Context, params ListParams) (ProductPage, error) {
	params.Status = Status(
		strings.ToLower(strings.TrimSpace(string(params.Status))),
	)

	if params.Status != "" && !params.Status.Valid() {
		return ProductPage{}, invalid("status", "must be draft, active or archived")
	}

	return s.listProducts(ctx, params, nil)
}

func (s *Service) ListMyProducts(ctx context.Context, ownerID uuid.UUID, params ListParams) (ProductPage, error) {
	if ownerID == uuid.Nil {
		return ProductPage{}, invalid("owner_id", "is required")
	}

	params.Status = Status(
		strings.ToLower(strings.TrimSpace(string(params.Status))),
	)

	if params.Status != "" && !params.Status.Valid() {
		return ProductPage{}, invalid("status", "must be draft, active or archived")
	}

	return s.listProducts(ctx, params, &ownerID)
}

func (s *Service) listProducts(ctx context.Context, params ListParams, ownerID *uuid.UUID) (ProductPage, error) {
	if params.Limit == 0 {
		params.Limit = defaultLimit
	}

	if params.Limit < 1 || params.Limit > maxLimit {
		return ProductPage{}, invalid("limit", "must be between 1 and 50")
	}

	if params.Offset < 0 {
		return ProductPage{}, invalid("offset", "must be zero or greater")
	}

	categorySlug := strings.ToLower(
		strings.TrimSpace(params.CategorySlug),
	)

	if categorySlug != "" {
		if len(categorySlug) > 100 || !slugRe.MatchString(categorySlug) {
			return ProductPage{}, invalid("category", "must be a valid category slug")
		}
	}

	items, total, err := s.products.ListProducts(
		ctx,
		ListFilter{OwnerID: ownerID, CategorySlug: categorySlug, Status: params.Status, Limit: params.Limit, Offset: params.Offset},
	)
	if err != nil {
		return ProductPage{}, err
	}

	return ProductPage{
		Items:  items,
		Total:  total,
		Limit:  params.Limit,
		Offset: params.Offset,
	}, nil
}

func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, actorID uuid.UUID, isAdmin bool, patch ProductPatch) (Product, error) {
	if actorID == uuid.Nil {
		return Product{}, invalid("actor_id", "is required")
	}

	if id == uuid.Nil {
		return Product{}, invalid("id", "must not be an empty UUID")
	}

	if patch.IsEmpty() {
		return Product{}, invalid("body", "provide at least one field to update")
	}

	if patch.Name != nil {
		value := strings.TrimSpace(*patch.Name)

		if n := utf8.RuneCountInString(value); n < 1 || n > 200 {
			return Product{}, invalid("name", "must be 1-200 characters")
		}

		patch.Name = &value
	}

	if patch.Description != nil {
		value := strings.TrimSpace(*patch.Description)

		if utf8.RuneCountInString(value) > 5000 {
			return Product{}, invalid("description", "must not exceed 5000 characters")
		}

		patch.Description = &value
	}

	if patch.PriceMinor != nil {
		if *patch.PriceMinor < 0 || *patch.PriceMinor > maxPriceMinor {
			return Product{}, invalid("price_minor", "must be between 0 and 100000000000")
		}
	}

	if patch.Currency != nil {
		value := strings.ToUpper(strings.TrimSpace(*patch.Currency))

		switch value {
		case "ETB", "USD":

		default:
			return Product{}, invalid("currency", "must be ETB or USD")
		}

		patch.Currency = &value
	}

	if patch.CategoryID != nil && *patch.CategoryID == uuid.Nil {
		return Product{}, invalid("category_id", "must not be an empty UUID")
	}

	if patch.Status != nil {
		value := Status(
			strings.ToLower(strings.TrimSpace(string(*patch.Status))),
		)

		if !value.Valid() {
			return Product{}, invalid("status", "must be draft, active or archived")
		}

		patch.Status = &value
	}

	return s.products.UpdateProduct(ctx, id, actorID, isAdmin, patch)
}

func (s *Service) GetProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]Product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > maxIDsPerLookup {
		return nil, invalid("ids", "too many ids")
	}
	return s.products.GetProductsByIDs(ctx, ids)
}
