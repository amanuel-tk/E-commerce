package inventory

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
	return &Repository{
		db: db,
	}
}

func scanStock(row pgx.Row) (Stock, error) {
	var stock Stock

	err := row.Scan(&stock.ProductID, &stock.OnHand, &stock.Reserved, &stock.UpdatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return Stock{}, ErrNotFound
	}

	if err != nil {
		return Stock{}, fmt.Errorf("scan stock: %w", err)
	}

	return stock, nil
}

func mapStockErr(err error) error {
	var pgErr *pgconn.PgError

	if errors.As(err, &pgErr) && pgErr.Code == "23514" {
		switch pgErr.ConstraintName {
		case "stock_items_on_hand_nonneg",
			"stock_items_reserved_lte_on_hand":
			return ErrStockTooLow
		}
	}
	return err
}

func (r *Repository) SetStock(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, isAdmin bool, onHand int) (Stock, error) {
	stock, err := scanStock(
		r.db.QueryRow(ctx, ` WITH permitted_product AS ( SELECT id FROM products WHERE id = $1 AND ( owner_id = $2 OR $3::boolean ) FOR SHARE ) INSERT INTO stock_items AS s ( product_id, on_hand ) SELECT id, $4 FROM permitted_product ON CONFLICT (product_id) DO UPDATE SET on_hand = EXCLUDED.on_hand, updated_at = now() RETURNING s.product_id, s.on_hand, s.reserved, s.updated_at`,
			productID,
			actorID,
			isAdmin,
			onHand,
		),
	)

	if err != nil {
		return Stock{}, fmt.Errorf("set stock: %w", mapStockErr(err))
	}

	return stock, nil
}

func (r *Repository) GetStock(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, isAdmin bool) (Stock, error) {
	return scanStock(
		r.db.QueryRow(ctx, `
			SELECT
				s.product_id,
				s.on_hand,
				s.reserved,
				s.updated_at
			FROM stock_items s
			JOIN products p ON p.id = s.product_id
			WHERE p.id = $1
			  AND (
			      p.owner_id = $2
			      OR $3::boolean
			  )
		`, productID, actorID, isAdmin))
}
