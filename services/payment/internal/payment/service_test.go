package payment

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Use a SEPARATE test database. The helper drops and recreates the payments table.
// PowerShell:
//
//	$env:TEST_DATABASE_URL = "postgres://user:pass@localhost:5432/ecom_test?sslmode=disable"
//	go test -race ./services/core/internal/payment/...
func newTestService(t *testing.T) (*Service, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	up, err := os.ReadFile("../../migrations/000001_payment.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if _, err := pool.Exec(ctx, `DROP TABLE IF EXISTS payments`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := pool.Exec(ctx, string(up)); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := NewService(NewRepository(pool), NewFake("http://localhost:8080"))
	return svc, pool
}

func TestCreatePayment_TwiceGivesOneRow(t *testing.T) {
	svc, pool := newTestService(t)
	ctx := context.Background()
	orderID := uuid.New()

	p1, err := svc.CreatePayment(ctx, orderID, 5000, "usd", "fake")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := svc.CreatePayment(ctx, orderID, 5000, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if p1.ID != p2.ID {
		t.Fatalf("different ids: %s vs %s", p1.ID, p2.ID)
	}
	if p1.ProviderRef == "" || p1.CheckoutURL == "" {
		t.Fatal("provider ref and checkout url must be set")
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM payments WHERE order_id = $1`, orderID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

func TestCreatePayment_ParallelGivesOneRow(t *testing.T) {
	svc, pool := newTestService(t)
	ctx := context.Background()
	orderID := uuid.New()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.CreatePayment(ctx, orderID, 100, "USD", "fake"); err != nil {
				t.Errorf("create: %v", err)
			}
		}()
	}
	wg.Wait()

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM payments WHERE order_id = $1`, orderID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

func TestCreatePayment_DifferentAmountIsConflict(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	orderID := uuid.New()

	if _, err := svc.CreatePayment(ctx, orderID, 5000, "USD", "fake"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.CreatePayment(ctx, orderID, 9999, "USD", "fake")
	if !errors.Is(err, ErrPaymentConflict) {
		t.Fatalf("err = %v, want ErrPaymentConflict", err)
	}
}

func TestCreatePayment_Validation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	if _, err := svc.CreatePayment(
		ctx, uuid.New(), -1, "USD", "fake",
	); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("err = %v, want ErrInvalidAmount", err)
	}

	if _, err := svc.CreatePayment(
		ctx, uuid.New(), 100, "US", "fake",
	); !errors.Is(err, ErrInvalidCurrency) {
		t.Fatalf("err = %v, want ErrInvalidCurrency", err)
	}
}

func TestSucceededThenFailedStaysSucceeded(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	p, err := svc.CreatePayment(ctx, uuid.New(), 100, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}

	changed, err := svc.MarkSucceeded(ctx, p.ID)
	if err != nil || !changed {
		t.Fatalf("MarkSucceeded: changed=%v err=%v", changed, err)
	}
	changed, err = svc.MarkFailed(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("MarkFailed must not change a succeeded payment")
	}

	got, err := svc.GetByOrderID(ctx, p.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusSucceeded {
		t.Fatalf("status = %s, want succeeded", got.Status)
	}
}

func TestParallelMarkSucceeded_OnlyOneChanges(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	p, err := svc.CreatePayment(ctx, uuid.New(), 100, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}

	const n = 20
	var changedCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			changed, err := svc.MarkSucceeded(ctx, p.ID)
			if err != nil {
				t.Errorf("MarkSucceeded: %v", err)
				return
			}
			if changed {
				changedCount.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := changedCount.Load(); got != 1 {
		t.Fatalf("changed count = %d, want exactly 1", got)
	}
}

func TestFakeProvider_SuccessAndFailureOnDemand(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	ok, err := svc.CreatePayment(ctx, uuid.New(), 100, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}
	bad, err := svc.CreatePayment(ctx, uuid.New(), 100, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.MarkSucceeded(ctx, ok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarkFailed(ctx, bad.ID); err != nil {
		t.Fatal(err)
	}

	gotOK, _ := svc.GetByOrderID(ctx, ok.OrderID)
	gotBad, _ := svc.GetByOrderID(ctx, bad.OrderID)
	if gotOK.Status != StatusSucceeded || gotBad.Status != StatusFailed {
		t.Fatalf("statuses = %s / %s", gotOK.Status, gotBad.Status)
	}
}

func TestCreatePayment_RepeatAfterFailedReturnsFailed(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	orderID := uuid.New()

	p, err := svc.CreatePayment(ctx, orderID, 100, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarkFailed(ctx, p.ID); err != nil {
		t.Fatal(err)
	}

	again, err := svc.CreatePayment(ctx, orderID, 100, "USD", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != p.ID || again.Status != StatusFailed {
		t.Fatalf("got id=%s status=%s, want same id and failed", again.ID, again.Status)
	}
}

func TestMark_NotFound(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.MarkSucceeded(context.Background(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestCreatePayment_InvalidProvider(t *testing.T) {
	svc := NewService(
		nil,
		NewFake("http://localhost:8080"),
	)

	_, err := svc.CreatePayment(
		context.Background(),
		uuid.New(),
		100,
		"ETB",
		"unknown",
	)

	if !errors.Is(err, ErrInvalidProvider) {
		t.Fatalf("err = %v, want ErrInvalidProvider", err)
	}
}
func TestCreatePayment_UnregisteredProvider(t *testing.T) {
	svc := NewService(
		nil,
		NewFake("http://localhost:8080"),
	)

	_, err := svc.CreatePayment(
		context.Background(),
		uuid.New(),
		100,
		"ETB",
		"chapa",
	)

	if !errors.Is(err, ErrInvalidProvider) {
		t.Fatalf("err = %v, want ErrInvalidProvider", err)
	}
}
