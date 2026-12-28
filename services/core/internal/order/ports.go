package order

import (
	"context"
	"time"

	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
	"github.com/google/uuid"
)

type StockItem struct {
	ProductID uuid.UUID
	Quantity  int
}

type Inventory interface {
	Reserve(ctx context.Context, orderID uuid.UUID, items []StockItem, ttl time.Duration) error
	Commit(ctx context.Context, orderID uuid.UUID) error
	Release(ctx context.Context, orderID uuid.UUID) error
}

type PaymentGateway interface {
	CreatePayment(ctx context.Context, orderID uuid.UUID, amountMinor int64, currency string, providerName string) (payment.Payment, error)
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (payment.Payment, error)
}
