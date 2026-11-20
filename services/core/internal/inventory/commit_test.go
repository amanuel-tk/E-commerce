package inventory

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCommit_Idempotent(t *testing.T) {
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

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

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

	_, err = db.Exec(ctx, `
		INSERT INTO stock_items (product_id, on_hand, reserved)
		VALUES ($1, 10, 0)
	`, productID)
	if err != nil {
		t.Fatalf("create test stock: %v", err)
	}

	svc := NewService(NewRepository(db))

	_, err = svc.Reserve(ctx, orderID, []Item{
		{ProductID: productID, Quantity: 3},
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("reserve stock: %v", err)
	}

	// Check the database after both commit calls.
	for attempt := 1; attempt <= 2; attempt++ {
		if err := svc.Commit(ctx, orderID); err != nil {
			t.Fatalf("commit attempt %d: %v", attempt, err)
		}

		var onHand, reserved int

		err = db.QueryRow(ctx, `
			SELECT on_hand, reserved
			FROM stock_items
			WHERE product_id = $1
		`, productID).Scan(&onHand, &reserved)
		if err != nil {
			t.Fatalf("read stock after commit %d: %v", attempt, err)
		}

		if onHand != 7 || reserved != 0 {
			t.Errorf(
				"commit %d: expected on_hand=7 reserved=0, got on_hand=%d reserved=%d",
				attempt,
				onHand,
				reserved,
			)
		}

		var status string

		err = db.QueryRow(ctx, `
			SELECT status
			FROM reservations
			WHERE order_id = $1
		`, orderID).Scan(&status)
		if err != nil {
			t.Fatalf("read reservation after commit %d: %v", attempt, err)
		}

		if status != string(StatusCommitted) {
			t.Errorf(
				"commit %d: expected committed, got %s",
				attempt,
				status,
			)
		}
	}
}
