package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
	"github.com/google/uuid"
)

func (s *Service) RunPaymentReconciliation(ctx context.Context, interval time.Duration, batchSize int) {

	if interval <= 0 || batchSize <= 0 {
		s.log.Error("invalid payment reconciliation configuration")
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	s.log.Info("payment reconciliation worker started", "interval", interval, "batch", batchSize)

	defer s.log.Info("payment reconciliation worker stopped")

	s.reconcilePayments(ctx, batchSize)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			s.reconcilePayments(ctx, batchSize)
		}
	}
}

func (s *Service) reconcilePayments(ctx context.Context, batchSize int) {

	after := uuid.Nil

	for ctx.Err() == nil {

		orders, err := s.store.ListUnfinishedPayments(ctx, after, batchSize)
		if err != nil {
			s.log.ErrorContext(ctx, "list unfinished payments failed", "err", err)
			return
		}

		if len(orders) == 0 {
			return
		}

		for _, o := range orders {

			if ctx.Err() != nil {
				return
			}

			if err := s.reconcilePayment(ctx, o); err != nil {
				s.log.WarnContext(ctx, "payment reconciliation failed", "order_id", o.ID, "err", err)
			}

			after = o.ID
		}

		if len(orders) < batchSize {
			return
		}
	}
}

func (s *Service) reconcilePayment(ctx context.Context, o Order) error {
	p, err := s.payments.GetByOrderID(ctx, o.ID)

	if errors.Is(err, payment.ErrNotFound) && o.Status == StatusAwaitingPayment {
		return nil
	}

	if err != nil {
		return fmt.Errorf("get payment: %w", err)
	}

	if p.OrderID != o.ID || p.AmountMinor != o.TotalMinor || p.Currency != o.Currency || p.Provider != o.PaymentProvider {

		return fmt.Errorf("payment does not match order")
	}

	switch p.Status {

	case payment.StatusSucceeded:
		return s.HandlePaymentResult(ctx, o.ID, true)

	case payment.StatusFailed, payment.StatusCancelled:
		if o.Status == StatusPaymentReceived {
			return fmt.Errorf("inconsistent payment status")
		}

		return s.HandlePaymentResult(ctx, o.ID, false)

	case payment.StatusPending:
		if o.Status == StatusPaymentReceived {
			return fmt.Errorf("inconsistent payment status")
		}

		return nil

	default:
		return fmt.Errorf("unknown payment status: %s", p.Status)
	}
}
