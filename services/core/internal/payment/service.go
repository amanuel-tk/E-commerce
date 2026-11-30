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
}

type Service struct {
	store    Store
	provider Provider
}

func NewService(store Store, provider Provider) *Service {
	return &Service{store: store, provider: provider}
}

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
func (s *Service) GetByProviderRef(ctx context.Context, ref string) (Payment, error) {
	return s.store.GetByProviderRef(ctx, ref)
}

func (s *Service) MarkSucceeded(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.store.Transition(ctx, id, StatusSucceeded)
}

func (s *Service) MarkFailed(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.store.Transition(ctx, id, StatusFailed)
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
