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

type Provider interface {
	Name() string
	CreatePayment(ctx context.Context, req CreateRequest) (ProviderPayment, error)
}
