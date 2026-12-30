package order

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

const orderCols = `id, user_id, status, total_minor, currency,payment_provider, idempotency_key, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanOrder(s scanner) (Order, error) {
	var o Order
	err := s.Scan(&o.ID, &o.UserID, &o.Status, &o.TotalMinor, &o.Currency, &o.PaymentProvider, &o.IdempotencyKey, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

func (r *Repository) CreateWithItems(ctx context.Context, o Order) (Order, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, false, err
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, total_minor, currency,payment_provider, idempotency_key)
		VALUES ($1, 'pending', $2, $3, $4, $5)
		ON CONFLICT (user_id, idempotency_key) DO NOTHING
		RETURNING `+orderCols,
		o.UserID, o.TotalMinor, o.Currency, o.PaymentProvider, o.IdempotencyKey)

	created, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := r.GetByUserKey(ctx, o.UserID, o.IdempotencyKey)
		return existing, false, err
	}
	if err != nil {
		return Order{}, false, err
	}

	batch := &pgx.Batch{}
	for _, it := range o.Items {
		batch.Queue(`
			INSERT INTO order_items (order_id, product_id, seller_id, name, unit_price_minor, quantity)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			created.ID, it.ProductID, it.SellerID, it.Name, it.UnitPriceMinor, it.Quantity)
	}
	br := tx.SendBatch(ctx, batch)
	for range o.Items {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return Order{}, false, err
		}
	}
	if err := br.Close(); err != nil {
		return Order{}, false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Order{}, false, err
	}
	created.Items = o.Items
	return created, true, nil
}

func (r *Repository) GetByUserKey(ctx context.Context, userID uuid.UUID, key string) (Order, error) {
	return r.getOrder(ctx,
		`SELECT `+orderCols+` FROM orders WHERE user_id = $1 AND idempotency_key = $2`, userID, key)
}

func (r *Repository) getOrder(ctx context.Context, sql string, args ...any) (Order, error) {
	o, err := scanOrder(r.db.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	o.Items, err = r.loadItems(ctx, o.ID)
	return o, err
}

func (r *Repository) loadItems(ctx context.Context, orderID uuid.UUID) ([]OrderItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT product_id, seller_id, name, unit_price_minor, quantity
		FROM order_items WHERE order_id = $1 ORDER BY product_id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []OrderItem
	for rows.Next() {
		var it OrderItem
		if err := rows.Scan(&it.ProductID, &it.SellerID, &it.Name, &it.UnitPriceMinor, &it.Quantity); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (Order, error) {
	return r.getOrder(ctx, `SELECT `+orderCols+` FROM orders WHERE id = $1`, id)
}

func (r *Repository) ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Order, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+orderCols+` FROM orders
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *Repository) Transition(ctx context.Context, id uuid.UUID, from []Status, to Status) (bool, error) {
	fromStr := make([]string, len(from))
	for i, s := range from {
		fromStr[i] = string(s)
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE orders
		SET status = $3, updated_at = now()
		WHERE id = $1 AND status = ANY($2)`, id, fromStr, string(to))
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}

	var exists bool
	err = r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, ErrNotFound
	}
	return false, nil
}

func (r *Repository) ListUnfinishedPayments(ctx context.Context, after uuid.UUID, limit int) ([]Order, error) {

	rows, err := r.db.Query(ctx, `
		SELECT `+orderCols+`
		FROM orders
		WHERE status IN ('awaiting_payment', 'payment_received')
		AND id > $1
		ORDER BY id
		LIMIT $2
	`, after, limit)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]Order, 0, limit)

	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}

		orders = append(orders, o)
	}

	return orders, rows.Err()
}
