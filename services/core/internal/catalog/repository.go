package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateCategory(ctx context.Context, c *Category) error {
	err := r.db.QueryRow(ctx, `	INSERT INTO categories (name, slug)	VALUES ($1, $2) RETURNING id, created_at, updated_at`, c.Name, c.Slug).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert category: %w", mapCategoryErr(err))
	}

	return nil
}

func mapCategoryErr(err error) error {
	var pgErr *pgconn.PgError

	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "categories_name_key", "categories_slug_key":
			return ErrCategoryTaken
		}
	}

	return err
}

func (r *Repository) CreateProduct(ctx context.Context, p *Product) error {
	err := r.db.QueryRow(ctx, `	INSERT INTO products (
			sku,
			name,
			description,
			price_minor,
			currency,
			category_id,
			status
		) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at, updated_at`, p.SKU, p.Name, p.Description, p.PriceMinor, p.Currency, p.CategoryID, string(p.Status)).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)

	if err != nil {
		return fmt.Errorf("insert product: %w", mapProductErr(err))
	}

	return nil
}

func mapProductErr(err error) error {
	var pgErr *pgconn.PgError

	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" &&
			pgErr.ConstraintName == "products_sku_key":
			return ErrSkuTaken

		case pgErr.Code == "23503" &&
			pgErr.ConstraintName == "products_category_fk":
			return ErrCategoryNotFound
		}
	}

	return err
}

func (r *Repository) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name, slug, created_at, updated_at FROM categories ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	categories := make([]Category, 0)

	for rows.Next() {
		var c Category

		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}

		categories = append(categories, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate categories: %w", err)
	}

	return categories, nil
}

func (r *Repository) UpdateCategory(ctx context.Context, id uuid.UUID, name, slug *string) (Category, error) {
	var c Category

	err := r.db.QueryRow(ctx, ` UPDATE categories SET name = COALESCE($2, name), slug = COALESCE($3, slug), updated_at = now() WHERE id = $1 RETURNING id, name, slug, created_at, updated_at`, id, name, slug).Scan(
		&c.ID,
		&c.Name,
		&c.Slug,
		&c.CreatedAt,
		&c.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}

	if err != nil {
		return Category{}, fmt.Errorf(
			"update category: %w",
			mapCategoryErr(err),
		)
	}

	return c, nil
}
