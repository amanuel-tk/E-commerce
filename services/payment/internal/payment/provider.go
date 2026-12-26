package payment

import (
	"context"

	"github.com/google/uuid"
)

type CreateRequest struct {
	OrderID     uuid.UUID
	AmountMinor int64
	Currency    string
}

type ProviderPayment struct {
	Ref         string
	CheckoutURL string
}
type ProviderVerification struct {
	Ref               string
	MerchantReference string
	AmountMinor       int64
	ServiceFeeMinor   int64
	Currency          string
	Status            string
}

type Provider interface {
	Name() string
	CreatePayment(ctx context.Context, req CreateRequest) (ProviderPayment, error)
}

type PaymentVerifier interface {
	VerifyPayment(ctx context.Context, providerRef string) (ProviderVerification, error)
}
