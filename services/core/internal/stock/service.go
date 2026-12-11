package stock

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

const maxStock = 1_000_000

type Actor struct {
	ID      uuid.UUID
	IsAdmin bool
}

type Service struct {
	cat Catalog
	inv Inventory
}

func NewService(cat Catalog, inv Inventory) *Service {
	return &Service{cat: cat, inv: inv}
}

func (s *Service) SetStock(ctx context.Context, actor Actor, productID uuid.UUID, onHand int) (Level, error) {
	if onHand < 0 || onHand > maxStock {
		return Level{}, fmt.Errorf("%w: on_hand must be between 0 and %d", ErrInvalid, maxStock)
	}
	if err := s.authorize(ctx, actor, productID); err != nil {
		return Level{}, err
	}
	return s.inv.SetStock(ctx, productID, onHand)
}

func (s *Service) GetStock(ctx context.Context, actor Actor, productID uuid.UUID) (Level, error) {
	if err := s.authorize(ctx, actor, productID); err != nil {
		return Level{}, err
	}
	return s.inv.GetStock(ctx, productID)
}

func (s *Service) authorize(ctx context.Context, actor Actor, productID uuid.UUID) error {
	if actor.ID == uuid.Nil || productID == uuid.Nil {
		return fmt.Errorf("%w: actor and product are required", ErrInvalid)
	}
	products, err := s.cat.GetProductsByIDs(ctx, []uuid.UUID{productID})
	if err != nil {
		return fmt.Errorf("load product: %w", err)
	}
	if len(products) == 0 {
		return ErrNotFound
	}
	if actor.IsAdmin {
		return nil
	}
	if owner := products[0].OwnerID; owner == nil || *owner != actor.ID {
		return ErrNotFound
	}
	return nil
}
