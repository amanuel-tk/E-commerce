package inventory

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) ExpireDue(ctx context.Context, limit int) (int, error) {
	if limit < 1 {
		return 0, invalid("limit", "must be greater than zero")
	}

	rows, err := r.db.Query(ctx, `SELECT id FROM reservations WHERE status = 'held' ORDER BY expires_at, id LIMIT $1`, limit)
	if err != nil {
		return 0, fmt.Errorf("find due reservations: %w", err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return 0, fmt.Errorf("read due reservation IDs: %w", err)
	}

	expired := 0
	for _, id := range ids {
		ok, err := r.expireOne(ctx, id)
		if err != nil {
			return expired, err
		}
		if ok {
			expired++
		}
	}

	return expired, nil
}

func (r *Repository) expireOne(ctx context.Context, id uuid.UUID) (bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin reservation expiry: %w", err)
	}
	defer rollback(ctx, tx)

	tag, err := tx.Exec(ctx, `UPDATE reservations SET status = 'expired' WHERE id = $1 AND status = 'held' AND expires_at <= clock_timestamp()`, id)
	if err != nil {
		return false, fmt.Errorf("mark reservation %s expired: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	items, err := getItems(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if len(items) == 0 {
		return false, fmt.Errorf("expire reservation %s: no items", id)
	}

	for _, item := range items {
		tag, err := tx.Exec(ctx, `UPDATE stock_items SET reserved = reserved - $2, updated_at = now() WHERE product_id = $1 AND reserved >= $2`, item.ProductID, item.Quantity)
		if err != nil {
			return false, fmt.Errorf("expire stock for product %s: %w", item.ProductID, err)
		}
		if tag.RowsAffected() != 1 {
			return false, fmt.Errorf("expire stock for product %s: reserved stock is missing or inconsistent", item.ProductID)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit reservation %s expiry: %w", id, err)
	}

	return true, nil
}
