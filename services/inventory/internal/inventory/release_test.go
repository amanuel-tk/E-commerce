package inventory

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRelease(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run this PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(db.Close)

	if err := db.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	svc := NewService(NewRepository(db))

	tests := []struct {
		name        string
		commitFirst bool
		wantOnHand  int
		wantStatus  ReservationStatus
	}{
		{
			name:       "held",
			wantOnHand: 10,
			wantStatus: StatusReleased,
		},
		{
			name:        "committed",
			commitFirst: true,
			wantOnHand:  7,
			wantStatus:  StatusCommitted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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

			_, err := db.Exec(ctx, `
				INSERT INTO stock_items (product_id, on_hand, reserved)
				VALUES ($1, 10, 0)
			`, productID)
			if err != nil {
				t.Fatalf("create test stock: %v", err)
			}

			_, err = svc.Reserve(ctx, orderID, []Item{
				{ProductID: productID, Quantity: 3},
			}, 15*time.Minute)
			if err != nil {
				t.Fatalf("reserve stock: %v", err)
			}

			if tt.commitFirst {
				if err := svc.Commit(ctx, orderID); err != nil {
					t.Fatalf("commit reservation: %v", err)
				}
			}

			// Check that repeating Release is safe.
			for attempt := 1; attempt <= 2; attempt++ {
				if err := svc.Release(ctx, orderID); err != nil {
					t.Fatalf("release attempt %d: %v", attempt, err)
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

				if onHand != tt.wantOnHand || reserved != 0 {
					t.Errorf(
						"release %d: expected on_hand=%d reserved=0, got on_hand=%d reserved=%d",
						attempt,
						tt.wantOnHand,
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
					t.Fatalf("read reservation: %v", err)
				}

				if status != string(tt.wantStatus) {
					t.Errorf(
						"expected status %s, got %s",
						tt.wantStatus,
						status,
					)
				}
			}
		})
	}

	t.Run("missing", func(t *testing.T) {
		err := svc.Release(ctx, uuid.New())
		if !errors.Is(err, ErrReservationNotFound) {
			t.Fatalf("expected ErrReservationNotFound, got %v", err)
		}
	})
}
