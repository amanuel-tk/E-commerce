package stock

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/amanuel-tk/E-commerce/services/core/internal/catalog"
)

type Level struct {
	ProductID uuid.UUID
	OnHand    int
	Reserved  int
	Available int
	UpdatedAt time.Time
}

type Inventory interface {
	SetStock(ctx context.Context, productID uuid.UUID, onHand int) (Level, error)
	GetStock(ctx context.Context, productID uuid.UUID) (Level, error)
}

type Catalog interface {
	GetProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]catalog.Product, error)
}
