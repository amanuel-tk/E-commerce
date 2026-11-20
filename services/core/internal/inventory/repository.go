package inventory

import (
	"context"
	"errors"
	"fmt"
	"time"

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

func rollback(ctx context.Context, tx pgx.Tx) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	_ = tx.Rollback(cleanupCtx)
}

func (r *Repository) Reserve(ctx context.Context, orderID uuid.UUID, items []Item, ttl time.Duration) (Reservation, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Reservation{}, false, fmt.Errorf("begin reservation: %w", err)
	}
	defer rollback(ctx, tx)

	reservation := Reservation{OrderID: orderID, Status: StatusHeld}

	err = tx.QueryRow(ctx, `
		INSERT INTO reservations (order_id,status,expires_at)
		VALUES ($1,'held',now() + make_interval(secs => $2::float8))
		ON CONFLICT (order_id) DO NOTHING
		RETURNING id, expires_at, created_at
	`, orderID, ttl.Seconds()).Scan(&reservation.ID, &reservation.ExpiresAt, &reservation.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		var status string

		err = tx.QueryRow(ctx, `SELECT id, status, expires_at, created_at FROM reservations WHERE order_id = $1 FOR UPDATE`, orderID).Scan(
			&reservation.ID,
			&status,
			&reservation.ExpiresAt,
			&reservation.CreatedAt,
		)

		if errors.Is(err, pgx.ErrNoRows) {
			return Reservation{}, false, ErrReservationNotFound
		}

		if err != nil {
			return Reservation{}, false, fmt.Errorf("get existing reservation: %w", err)
		}

		reservation.Status = ReservationStatus(status)

		reservation.Items, err = getItems(ctx, tx, reservation.ID)
		if err != nil {
			return Reservation{}, false, err
		}

		if err := tx.Commit(ctx); err != nil {
			return Reservation{}, false, fmt.Errorf("finish reservation lookup: %w", err)
		}

		return reservation, false, nil
	}

	if err != nil {
		return Reservation{}, false, fmt.Errorf("insert reservation: %w", err)
	}

	sorted := sortedByProduct(items)
	short := make([]uuid.UUID, 0)

	for _, item := range sorted {
		tag, err := tx.Exec(ctx, `UPDATE stock_items SET reserved = reserved + $2, updated_at = now() WHERE product_id = $1 AND on_hand - reserved >= $2`, item.ProductID, item.Quantity)

		if err != nil {
			return Reservation{}, false, fmt.Errorf("reserve product %s: %w", item.ProductID, err)
		}

		if tag.RowsAffected() == 0 {
			short = append(short, item.ProductID)
		}
	}

	if len(short) > 0 {
		return Reservation{}, false, &InsufficientStockError{ProductIDs: short}
	}

	for _, item := range sorted {
		_, err := tx.Exec(ctx, `INSERT INTO reservation_items (reservation_id,product_id,quantity)VALUES ($1, $2, $3)`, reservation.ID, item.ProductID, item.Quantity)

		if err != nil {
			return Reservation{}, false, fmt.Errorf("insert reservation item: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Reservation{}, false, fmt.Errorf("commit reservation: %w", err)
	}

	reservation.Items = sorted

	return reservation, true, nil
}

func getItems(ctx context.Context, tx pgx.Tx, reservationID uuid.UUID) ([]Item, error) {
	rows, err := tx.Query(ctx, `SELECT product_id, quantity FROM reservation_items WHERE reservation_id = $1 ORDER BY product_id`, reservationID)

	if err != nil {
		return nil, fmt.Errorf("get reservation items: %w", err)
	}
	defer rows.Close()

	items := make([]Item, 0)

	for rows.Next() {
		var item Item

		if err := rows.Scan(&item.ProductID, &item.Quantity); err != nil {
			return nil, fmt.Errorf("scan reservation item: %w", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reservation items: %w", err)
	}

	return items, nil
}

func (r *Repository) Commit(ctx context.Context, orderID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin commit reservation: %w", err)
	}
	defer rollback(ctx, tx)

	var reservationID uuid.UUID
	var status string

	err = tx.QueryRow(ctx, `SELECT id, status FROM reservations WHERE order_id = $1 FOR UPDATE`, orderID).Scan(&reservationID, &status)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReservationNotFound
	}
	if err != nil {
		return fmt.Errorf("lock reservation for commit: %w", err)
	}

	switch ReservationStatus(status) {
	case StatusCommitted:
		return nil
	case StatusHeld:
	default:
		return ErrReservationClosed
	}
	tag, err := tx.Exec(ctx, `UPDATE reservations SET status = 'committed' WHERE id = $1 AND status = 'held' AND expires_at > clock_timestamp()`, reservationID)
	if err != nil {
		return fmt.Errorf("mark reservation committed: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrReservationClosed
	}

	items, err := getItems(ctx, tx, reservationID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fmt.Errorf("commit reservation %s: no items", reservationID)
	}

	for _, item := range items {
		tag, err := tx.Exec(ctx, `UPDATE stock_items SET on_hand = on_hand - $2, reserved = reserved - $2, updated_at = now() WHERE product_id = $1 AND reserved >= $2`, item.ProductID, item.Quantity)
		if err != nil {
			return fmt.Errorf("commit stock for product %s: %w", item.ProductID, err)
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("commit stock for product %s: reserved stock is missing or inconsistent", item.ProductID)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit reservation transaction: %w", err)
	}

	return nil
}

func (r *Repository) Release(ctx context.Context, orderID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin release reservation: %w", err)
	}
	defer rollback(ctx, tx)

	var reservationID uuid.UUID
	var status string

	err = tx.QueryRow(ctx, `SELECT id, status FROM reservations WHERE order_id = $1 FOR UPDATE`, orderID).Scan(&reservationID, &status)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReservationNotFound
	}
	if err != nil {
		return fmt.Errorf("lock reservation for release: %w", err)
	}

	if ReservationStatus(status) != StatusHeld {
		return nil
	}

	tag, err := tx.Exec(ctx, `UPDATE reservations SET status = 'released' WHERE id = $1 AND status = 'held'`, reservationID)
	if err != nil {
		return fmt.Errorf("mark reservation released: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrReservationClosed
	}

	items, err := getItems(ctx, tx, reservationID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fmt.Errorf("release reservation %s: no items", reservationID)
	}

	for _, item := range items {
		tag, err := tx.Exec(ctx, `UPDATE stock_items SET reserved = reserved - $2, updated_at = now() WHERE product_id = $1 AND reserved >= $2`, item.ProductID, item.Quantity)
		if err != nil {
			return fmt.Errorf("release stock for product %s: %w", item.ProductID, err)
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("release stock for product %s: reserved stock is missing or inconsistent", item.ProductID)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("release reservation transaction: %w", err)
	}

	return nil
}
