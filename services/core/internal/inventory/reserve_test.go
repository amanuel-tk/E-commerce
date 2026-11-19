package inventory

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReserve_Idempotent(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run this PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(db.Close)

	if err := db.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	productID := uuid.New()
	orderID := uuid.New()

	// Cleanup runs even if a later assertion fails.
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		// reservation_items are deleted by ON DELETE CASCADE.
		if _, err := db.Exec(
			cleanupCtx,
			`DELETE FROM reservations WHERE order_id = $1`,
			orderID,
		); err != nil {
			t.Errorf("clean up reservation: %v", err)
		}

		if _, err := db.Exec(
			cleanupCtx,
			`DELETE FROM stock_items WHERE product_id = $1`,
			productID,
		); err != nil {
			t.Errorf("clean up stock: %v", err)
		}
	})

	// Inventory has no foreign key to products, so no catalog fixture is needed.
	_, err = db.Exec(ctx, `
		INSERT INTO stock_items (product_id, on_hand, reserved)
		VALUES ($1, 10, 0)
	`, productID)
	if err != nil {
		t.Fatalf("create test stock: %v", err)
	}

	svc := NewService(NewRepository(db))
	items := []Item{
		{ProductID: productID, Quantity: 3},
	}

	first, err := svc.Reserve(ctx, orderID, items, 15*time.Minute)
	if err != nil {
		t.Fatalf("first reserve: %v", err)
	}
	if first.ID == uuid.Nil || first.Status != StatusHeld {
		t.Fatalf("expected a held reservation with an ID, got %+v", first)
	}

	second, err := svc.Reserve(ctx, orderID, items, 15*time.Minute)
	if err != nil {
		t.Fatalf("repeat reserve: %v", err)
	}

	if second.ID != first.ID {
		t.Errorf("reservation ID changed: first=%s second=%s", first.ID, second.ID)
	}
	if second.OrderID != orderID || second.Status != StatusHeld {
		t.Errorf("unexpected repeat reservation: %+v", second)
	}
	if !second.ExpiresAt.Equal(first.ExpiresAt) {
		t.Errorf("repeat reserve changed the expiry time")
	}
	if !slices.Equal(first.Items, items) || !slices.Equal(second.Items, items) {
		t.Errorf("reservation items changed: first=%v second=%v", first.Items, second.Items)
	}

	var onHand, reserved int
	err = db.QueryRow(ctx, `
		SELECT on_hand, reserved
		FROM stock_items
		WHERE product_id = $1
	`, productID).Scan(&onHand, &reserved)
	if err != nil {
		t.Fatalf("read stock: %v", err)
	}

	if onHand != 10 || reserved != 3 {
		t.Errorf("expected on_hand=10 reserved=3, got on_hand=%d reserved=%d", onHand, reserved)
	}

	var count int
	err = db.QueryRow(ctx, `
		SELECT count(*)
		FROM reservations
		WHERE order_id = $1
	`, orderID).Scan(&count)
	if err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if count != 1 {
		t.Errorf("expected one reservation, got %d", count)
	}
}
