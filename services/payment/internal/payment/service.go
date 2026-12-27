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
	store     Store
	providers map[string]Provider
	onResult  ResultHook
}

func NewService(store Store, providers ...Provider) *Service {
	registry := make(map[string]Provider, len(providers))

	for _, provider := range providers {
		registry[provider.Name()] = provider
	}

	return &Service{
		store:     store,
		providers: registry,
	}
}

func (s *Service) SetOnResult(h ResultHook) { s.onResult = h }

func (s *Service) CreatePayment(ctx context.Context, orderID uuid.UUID, amountMinor int64, currency string, providerName string) (Payment, error) {

	if amountMinor < 0 {
		return Payment{}, ErrInvalidAmount
	}

	currency = strings.ToUpper(strings.TrimSpace(currency))

	if !validCurrency(currency) {
		return Payment{}, ErrInvalidCurrency
	}

	providerName = strings.ToLower(strings.TrimSpace(providerName))

	provider, ok := s.providers[providerName]
	if !ok {
		return Payment{}, ErrInvalidProvider
	}

	p, _, err := s.store.Insert(ctx, Payment{
		OrderID:     orderID,
		Provider:    providerName,
		AmountMinor: amountMinor,
		Currency:    currency,
	})

	if err != nil {
		return Payment{}, fmt.Errorf("insert payment: %w", err)
	}

	if p.AmountMinor != amountMinor ||
		p.Currency != currency ||
		p.Provider != providerName {
		return Payment{}, ErrPaymentConflict
	}

	if p.Status != StatusPending || p.ProviderRef != "" {
		return p, nil
	}

	pp, err := provider.CreatePayment(ctx, CreateRequest{
		OrderID:     p.OrderID,
		AmountMinor: p.AmountMinor,
		Currency:    p.Currency,
	})

	if err != nil {
		return Payment{}, fmt.Errorf("%w: %w", ErrProvider, err)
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

	p, err := s.store.GetByID(ctx, id)
	if err != nil {
		return false, err
	}

	if p.Provider != "fake" {
		return false, ErrManualTransitionForbidden
	}

	changed, err := s.store.Transition(ctx, id, to)
	if err != nil || !changed || s.onResult == nil {
		return changed, err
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

func (s *Service) ProcessChapaPayment(ctx context.Context, orderID uuid.UUID, chapaRef string) error {

	chapaRef = strings.TrimSpace(chapaRef)

	if orderID == uuid.Nil {
		return fmt.Errorf("order_id is required")
	}

	if chapaRef == "" {
		return fmt.Errorf("chapa reference is required")
	}

	p, err := s.store.GetByOrderID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("get payment by order id: %w", err)
	}

	if p.Provider != "chapa" {
		return ErrInvalidProvider
	}

	if p.ProviderRef == "" {
		return fmt.Errorf("payment provider reference is missing")
	}

	provider, ok := s.providers["chapa"]
	if !ok {
		return ErrInvalidProvider
	}

	verifier, ok := provider.(PaymentVerifier)
	if !ok {
		return fmt.Errorf("chapa provider does not support verification")
	}

	result, err := verifier.VerifyPayment(ctx, p.ProviderRef)

	if err != nil {
		return fmt.Errorf("verify chapa payment: %w", err)
	}

	if result.Ref != chapaRef {
		return fmt.Errorf("chapa payment reference mismatch")
	}
	if p.ProviderRef == chapaMerchantReference(p.OrderID) &&
		result.MerchantReference != p.ProviderRef {
		return fmt.Errorf("chapa merchant reference mismatch")
	}

	if result.Status != "SUCCESS" {
		return fmt.Errorf("chapa payment is not successful: %s", result.Status)
	}

	if result.Currency != p.Currency {
		return fmt.Errorf("payment currency mismatch")
	}
	if result.ServiceFeeMinor < 0 || result.ServiceFeeMinor > result.AmountMinor {
		return fmt.Errorf("invalid chapa service fee")
	}
	orderAmount := result.AmountMinor - result.ServiceFeeMinor

	if orderAmount != p.AmountMinor {
		return fmt.Errorf("payment amount mismatch: expected %d, received %d after fee", p.AmountMinor, orderAmount)
	}

	if p.Status == StatusSucceeded {
		return nil
	}

	changed, err := s.store.Transition(ctx, p.ID, StatusSucceeded)

	if err != nil {
		return fmt.Errorf("update verified payment status: %w", err)
	}

	if !changed {
		current, err := s.store.GetByID(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("reload payment: %w", err)
		}

		if current.Status != StatusSucceeded {
			return fmt.Errorf("verified payment cannot transition from %s", current.Status)
		}
	}

	return nil
}

func (s *Service) ProcessChapaWebhook(ctx context.Context, merchantRef string, chapaRef string) error {
	merchantRef = strings.TrimSpace(merchantRef)
	chapaRef = strings.TrimSpace(chapaRef)

	if chapaRef == "" {
		return fmt.Errorf("chapa reference is required")
	}

	if merchantRef == "" {
		provider, ok := s.providers["chapa"]
		if !ok {
			return ErrInvalidProvider
		}

		verifier, ok := provider.(PaymentVerifier)
		if !ok {
			return fmt.Errorf("chapa provider does not support verification")
		}

		result, err := verifier.VerifyPayment(ctx, chapaRef)
		if err != nil {
			return fmt.Errorf("verify chapa payment: %w", err)
		}

		if result.Ref != chapaRef {
			return fmt.Errorf("chapa reference mismatch")
		}

		merchantRef = strings.TrimSpace(result.MerchantReference)
	}

	if merchantRef == "" {
		return fmt.Errorf("merchant reference is missing")
	}

	p, err := s.store.GetByProviderRef(ctx, merchantRef)
	if err != nil {
		return fmt.Errorf("find payment by merchant reference: %w", err)
	}

	if p.Provider != "chapa" {
		return ErrInvalidProvider
	}

	if merchantRef != chapaMerchantReference(p.OrderID) {
		return fmt.Errorf("merchant reference mismatch")
	}

	return s.ProcessChapaPayment(ctx, p.OrderID, chapaRef)
}
