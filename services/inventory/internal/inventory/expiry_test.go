package inventory

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newExpiryTestRepo(t *testing.T) (context.Context, *Repository, *pgxpool.Pool) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database config: %v", err)
	}
	schema := "inventory_expiry_test_" + strings.ReplaceAll(uuid.New().String(), "-", "")
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 4

	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(db.Close)
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := db.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := db.Exec(cleanupCtx, "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	_, err = db.Exec(ctx, `
		CREATE TABLE stock_items (
			product_id uuid PRIMARY KEY,
			on_hand integer NOT NULL DEFAULT 0 CHECK (on_hand >= 0),
			reserved integer NOT NULL DEFAULT 0 CHECK (reserved >= 0),
			updated_at timestamptz NOT NULL DEFAULT now(),
			CHECK (reserved <= on_hand)
		);
		CREATE TABLE reservations (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id uuid NOT NULL UNIQUE,
			status text NOT NULL CHECK (status IN ('held','committed','released','expired')),
			expires_at timestamptz NOT NULL,
			created_at timestamptz NOT NULL DEFAULT now()
		);
		CREATE INDEX ON reservations (expires_at) WHERE status = 'held';
		CREATE TABLE reservation_items (
			reservation_id uuid NOT NULL REFERENCES reservations(id) ON DELETE CASCADE,
			product_id uuid NOT NULL,
			quantity integer NOT NULL CHECK (quantity > 0),
			PRIMARY KEY (reservation_id, product_id)
		);
	`)
	if err != nil {
		t.Fatalf("create test tables: %v", err)
	}
	return ctx, NewRepository(db), db
}

func addExpiryFixture(t *testing.T, ctx context.Context, db *pgxpool.Pool,
	status string, due bool, onHand, reserved, quantity int,
) (uuid.UUID, uuid.UUID) {
	t.Helper()
	productID, orderID, reservationID := uuid.New(), uuid.New(), uuid.New()
	if _, err := db.Exec(ctx, `
		INSERT INTO stock_items (product_id, on_hand, reserved)
		VALUES ($1, $2, $3)
	`, productID, onHand, reserved); err != nil {
		t.Fatalf("insert stock: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO reservations (id, order_id, status, expires_at)
		VALUES ($1, $2, $3, CASE WHEN $4
			THEN statement_timestamp() - interval '1 minute'
			ELSE statement_timestamp() + interval '1 hour' END)
	`, reservationID, orderID, status, due); err != nil {
		t.Fatalf("insert reservation: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO reservation_items (reservation_id, product_id, quantity)
		VALUES ($1, $2, $3)
	`, reservationID, productID, quantity); err != nil {
		t.Fatalf("insert item: %v", err)
	}
	return productID, orderID
}

func assertExpiryFixture(t *testing.T, ctx context.Context, db *pgxpool.Pool,
	productID, orderID uuid.UUID, wantOnHand, wantReserved int, wantStatus string,
) {
	t.Helper()
	var onHand, reserved int
	if err := db.QueryRow(ctx, `
		SELECT on_hand, reserved FROM stock_items WHERE product_id = $1
	`, productID).Scan(&onHand, &reserved); err != nil {
		t.Fatalf("read stock: %v", err)
	}
	if onHand != wantOnHand || reserved != wantReserved {
		t.Fatalf("stock = (%d, %d), want (%d, %d)", onHand, reserved, wantOnHand, wantReserved)
	}
	var status string
	if err := db.QueryRow(ctx, `
		SELECT status FROM reservations WHERE order_id = $1
	`, orderID).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != wantStatus {
		t.Fatalf("status = %q, want %q", status, wantStatus)
	}
}

func TestExpireDue_StatesAndRepeat(t *testing.T) {
	ctx, repo, db := newExpiryTestRepo(t)
	tests := []struct {
		status    string
		due       bool
		onHand    int
		reserved  int
		wantHeld  int
		wantState string
	}{
		{"held", true, 10, 3, 0, "expired"},
		{"held", false, 10, 3, 3, "held"},
		{"committed", true, 7, 0, 0, "committed"},
		{"released", true, 10, 0, 0, "released"},
		{"expired", true, 10, 0, 0, "expired"},
	}
	var products, orders []uuid.UUID
	for _, tt := range tests {
		product, order := addExpiryFixture(t, ctx, db, tt.status, tt.due, tt.onHand, tt.reserved, 3)
		products, orders = append(products, product), append(orders, order)
	}
	for attempt, want := range []int{1, 0} {
		got, err := repo.ExpireDue(ctx, 10)
		if err != nil || got != want {
			t.Fatalf("expiry attempt %d = %d, %v; want %d, nil", attempt+1, got, err, want)
		}
		for i, tt := range tests {
			assertExpiryFixture(t, ctx, db, products[i], orders[i], tt.onHand, tt.wantHeld, tt.wantState)
		}
	}
}

func TestExpireDue_BatchLimit(t *testing.T) {
	ctx, repo, db := newExpiryTestRepo(t)
	for i := 0; i < 3; i++ {
		addExpiryFixture(t, ctx, db, "held", true, 10, 2, 2)
	}
	for _, want := range []int{2, 1, 0} {
		if got, err := repo.ExpireDue(ctx, 2); err != nil || got != want {
			t.Fatalf("ExpireDue = %d, %v; want %d, nil", got, err, want)
		}
	}
}

func TestExpireDue_ConcurrentWorkers(t *testing.T) {
	ctx, repo, db := newExpiryTestRepo(t)
	product, order := addExpiryFixture(t, ctx, db, "held", true, 10, 3, 3)
	type result struct {
		n   int
		err error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			n, err := repo.ExpireDue(ctx, 10)
			results <- result{n, err}
		}()
	}
	close(start)
	total := 0
	for i := 0; i < 2; i++ {
		got := <-results
		if got.err != nil {
			t.Errorf("expire concurrently: %v", got.err)
		}
		total += got.n
	}
	if total != 1 {
		t.Fatalf("workers expired %d reservations, want 1", total)
	}
	assertExpiryFixture(t, ctx, db, product, order, 10, 0, "expired")
}

func TestExpireDue_RollsBackOnInconsistentStock(t *testing.T) {
	ctx, repo, db := newExpiryTestRepo(t)
	product, order := addExpiryFixture(t, ctx, db, "held", true, 10, 3, 3)
	missingProduct := uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")
	if _, err := db.Exec(ctx, `
		INSERT INTO reservation_items (reservation_id, product_id, quantity)
		SELECT id, $2, 1 FROM reservations WHERE order_id = $1
	`, order, missingProduct); err != nil {
		t.Fatalf("insert inconsistent item: %v", err)
	}
	if n, err := repo.ExpireDue(ctx, 10); err == nil || n != 0 {
		t.Fatalf("ExpireDue = %d, %v; want 0 and an error", n, err)
	}
	assertExpiryFixture(t, ctx, db, product, order, 10, 3, "held")
}

type expiryWorkerTestStore struct {
	run func(context.Context, int) (int, error)
}

func (s expiryWorkerTestStore) ExpireDue(ctx context.Context, limit int) (int, error) {
	return s.run(ctx, limit)
}

func TestExpiryWorker_DrainsAtStartupAndStops(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	swept := make(chan struct{})
	done := make(chan struct{})
	calls := 0
	store := expiryWorkerTestStore{run: func(ctx context.Context, limit int) (int, error) {
		calls++
		if limit != 2 {
			return 0, invalid("limit", "expected 2")
		}
		if calls == 1 {
			return 2, nil
		}
		close(swept)
		return 0, nil
	}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := NewExpiryWorker(store, logger, time.Hour, 2)
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	select {
	case <-swept:
	case <-ctx.Done():
		t.Fatal("worker did not drain a full startup batch")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
	if calls != 2 {
		t.Fatalf("worker made %d calls, want 2", calls)
	}
}
