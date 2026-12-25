package payment

import (
	"context"

	"github.com/google/uuid"
)

type HTTPGateway interface {
	GetByProviderRef(ctx context.Context, providerRef string) (Payment, error)
	MarkSucceeded(ctx context.Context, paymentID uuid.UUID) (bool, uuid.UUID, error)
	MarkFailed(ctx context.Context, paymentID uuid.UUID) (bool, uuid.UUID, error)
}

type ResultHandler func(ctx context.Context, orderID uuid.UUID, succeeded bool) error
