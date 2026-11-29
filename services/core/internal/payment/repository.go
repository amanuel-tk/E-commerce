package payment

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

const columns = `id, order_id, provider, provider_ref, checkout_url,
	amount_minor, currency, status, created_at, updated_at`

func scanPayment(row pgx.Row) (Payment, error) {
	var p Payment
	err := row.Scan(&p.ID, &p.OrderID, &p.Provider, &p.ProviderRef, &p.CheckoutURL,
		&p.AmountMinor, &p.Currency, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

func (r *Repository) one(ctx context.Context, sql string, args ...any) (Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrNotFound
	}
	return p, err
}

func (r *Repository) Insert(ctx context.Context, p Payment) (Payment, bool, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO payments (order_id, provider, amount_minor, currency)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (order_id) DO NOTHING
		RETURNING `+columns,
		p.OrderID, p.Provider, p.AmountMinor, p.Currency)

	got, err := scanPayment(row)
	if err == nil {
		return got, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, false, err
	}
	existing, err := r.GetByOrderID(ctx, p.OrderID)
	return existing, false, err
}

func (r *Repository) GetByOrderID(ctx context.Context, orderID uuid.UUID) (Payment, error) {
	return r.one(ctx, `SELECT `+columns+` FROM payments WHERE order_id = $1`, orderID)
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (Payment, error) {
	return r.one(ctx, `SELECT `+columns+` FROM payments WHERE id = $1`, id)
}

func (r *Repository) SetProviderRef(ctx context.Context, id uuid.UUID, ref, checkoutURL string) (Payment, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE payments
		SET provider_ref = $2, checkout_url = $3, updated_at = now()
		WHERE id = $1 AND status = 'pending' AND provider_ref = ''
		RETURNING `+columns, id, ref, checkoutURL)

	p, err := scanPayment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return r.GetByID(ctx, id)
	}
	return p, err
}

func (r *Repository) GetByProviderRef(ctx context.Context, ref string) (Payment, error) {
	return r.one(ctx, `SELECT `+columns+` FROM payments WHERE provider_ref = $1`, ref)
}

func (r *Repository) Transition(ctx context.Context, id uuid.UUID, to Status) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE payments
		SET status = $2, updated_at = now()
		WHERE id = $1 AND status = 'pending'`, id, string(to))
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}

	var exists bool
	err = r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payments WHERE id = $1)`, id).Scan(&exists)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, ErrNotFound
	}
	return false, nil // safe no-op
}
