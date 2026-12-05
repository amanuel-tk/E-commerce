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
			owner_id,
			sku,
			name,
			description,
			price_minor,
			currency,
			category_id,
			status
		) VALUES ($1, $2, $3, $4, $5, $6, $7,$8) RETURNING id, created_at, updated_at`, p.OwnerID, p.SKU, p.Name, p.Description, p.PriceMinor, p.Currency, p.CategoryID, string(p.Status)).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)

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

const productCols = `p.id, p.owner_id, p.sku, p.name, p.description, p.price_minor, p.currency, p.category_id, p.status, p.created_at, p.updated_at`

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	var status string

	err := row.Scan(&p.ID, &p.OwnerID, &p.SKU, &p.Name, &p.Description, &p.PriceMinor, &p.Currency, &p.CategoryID, &status, &p.CreatedAt, &p.UpdatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}

	if err != nil {
		return Product{}, fmt.Errorf("scan product: %w", err)
	}

	p.Status = Status(status)

	return p, nil
}

func (r *Repository) ListProducts(ctx context.Context, filter ListFilter) ([]Product, int, error) {
	const fromAndWhere = ` FROM products p JOIN categories c ON c.id = p.category_id WHERE ($1::text = '' OR p.status = $1) AND ($2::text = '' OR c.slug = $2) AND ($3::uuid IS NULL OR p.owner_id = $3) `

	var total int

	err := r.db.QueryRow(ctx, `SELECT count(*)`+fromAndWhere, string(filter.Status), filter.CategorySlug, filter.OwnerID).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	rows, err := r.db.Query(
		ctx,
		`SELECT `+productCols+fromAndWhere+` ORDER BY p.created_at DESC, p.id DESC LIMIT $4 OFFSET $5 `,
		string(filter.Status),
		filter.CategorySlug,
		filter.OwnerID,
		filter.Limit,
		filter.Offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]Product, 0)

	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, p)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate products: %w", err)
	}

	return items, total, nil
}

func (r *Repository) UpdateProduct(ctx context.Context, id uuid.UUID, actorID uuid.UUID, isAdmin bool, patch ProductPatch) (Product, error) {
	var status *string

	if patch.Status != nil {
		value := string(*patch.Status)
		status = &value
	}

	p, err := scanProduct(
		r.db.QueryRow(ctx, `
			UPDATE products AS p
			SET name = COALESCE($2, p.name),
			    description = COALESCE($3, p.description),
			    price_minor = COALESCE($4, p.price_minor),
			    currency = COALESCE($5, p.currency),
			    category_id = COALESCE($6, p.category_id),
			    status = COALESCE($7, p.status),
			    updated_at = now()
			WHERE p.id = $1
			  AND (p.owner_id = $8 OR $9::boolean)
			RETURNING `+productCols,
			id,
			patch.Name,
			patch.Description,
			patch.PriceMinor,
			patch.Currency,
			patch.CategoryID,
			status,
			actorID,
			isAdmin,
		),
	)

	if err != nil {
		return Product{}, fmt.Errorf("update product: %w", mapProductErr(err))
	}

	return p, nil
}

func (r *Repository) GetProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]Product, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+productCols+` FROM products p WHERE p.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("get products by ids: %w", err)
	}
	defer rows.Close()

	items := make([]Product, 0, len(ids))
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return items, nil
}
