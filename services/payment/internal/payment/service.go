package payment

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type Store interface {
	Insert(ctx context.Context, p Payment) (Payment, bool, error)
	SetProviderRef(ctx context.Context, id uuid.UUID, ref, checkoutURL string) (Payment, error)
	GetByProviderRef(ctx context.Context, ref string) (Payment, error)
	Transition(ctx context.Context, id uuid.UUID, to Status) (bool, error)
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (Payment, error)
	GetByID(ctx context.Context, id uuid.UUID) (Payment, error) // new

}

type ResultHook func(ctx context.Context, orderID uuid.UUID, succeeded bool) error

type Service struct {
	store    Store
	provider Provider
	onResult ResultHook
}

func NewService(store Store, provider Provider) *Service {
	return &Service{store: store, provider: provider}
}

func (s *Service) SetOnResult(h ResultHook) { s.onResult = h }

func (s *Service) CreatePayment(ctx context.Context, orderID uuid.UUID, amountMinor int64, currency string) (Payment, error) {
	if amountMinor < 0 {
		return Payment{}, ErrInvalidAmount
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !validCurrency(currency) {
		return Payment{}, ErrInvalidCurrency
	}

	p, _, err := s.store.Insert(ctx, Payment{OrderID: orderID, Provider: s.provider.Name(), AmountMinor: amountMinor, Currency: currency})
	if err != nil {
		return Payment{}, fmt.Errorf("insert payment: %w", err)
	}

	if p.AmountMinor != amountMinor || p.Currency != currency {
		return Payment{}, ErrPaymentConflict
	}

	if p.Status != StatusPending || p.ProviderRef != "" {
		return p, nil
	}

	pp, err := s.provider.CreatePayment(ctx, CreateRequest{
		OrderID:     p.OrderID,
		AmountMinor: p.AmountMinor,
		Currency:    p.Currency,
	})
	if err != nil {
		return Payment{}, fmt.Errorf("%w: %v", ErrProvider, err)
	}

	p, err = s.store.SetProviderRef(ctx, p.ID, pp.Ref, pp.CheckoutURL)
	if err != nil {
		return Payment{}, fmt.Errorf("save provider ref: %w", err)
	}
	return p, nil
}
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (Payment, error) {
	return s.store.GetByID(ctx, id)
}
func (s *Service) GetByProviderRef(ctx context.Context, ref string) (Payment, error) {
	return s.store.GetByProviderRef(ctx, ref)
}

func (s *Service) MarkSucceeded(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.mark(ctx, id, StatusSucceeded)
}

func (s *Service) MarkFailed(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.mark(ctx, id, StatusFailed)
}

func (s *Service) mark(ctx context.Context, id uuid.UUID, to Status) (bool, error) {
	changed, err := s.store.Transition(ctx, id, to)
	if err != nil || !changed || s.onResult == nil {
		return changed, err
	}

	// Only the winner of the race gets here, so the hook runs once per payment.
	p, err := s.store.GetByID(ctx, id)
	if err != nil {
		return true, fmt.Errorf("load payment for hook: %w", err)
	}
	if err := s.onResult(ctx, p.OrderID, to == StatusSucceeded); err != nil {
		return true, fmt.Errorf("order hook: %w", err)
	}
	return true, nil
}

func (s *Service) GetByOrderID(ctx context.Context, orderID uuid.UUID) (Payment, error) {
	return s.store.GetByOrderID(ctx, orderID)
}

func validCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
