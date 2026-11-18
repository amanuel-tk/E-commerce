package inventory

import (
	"context"

	"github.com/google/uuid"
)

type Store interface {
	SetStock(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, isAdmin bool, onHand int) (Stock, error)
	GetStock(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, isAdmin bool) (Stock, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{
		store: store,
	}
}

const maxStock = 1_000_000

func (s *Service) SetStock(ctx context.Context, actor Actor, productID uuid.UUID, onHand int) (Stock, error) {
	if actor.ID == uuid.Nil {
		return Stock{}, invalid("actor_id", "is required")
	}

	if productID == uuid.Nil {
		return Stock{}, invalid("product_id", "is required")
	}

	if onHand < 0 || onHand > maxStock {
		return Stock{}, invalid("on_hand", "must be between 0 and 1000000")
	}

	return s.store.SetStock(ctx, productID, actor.ID, actor.IsAdmin, onHand)
}

func (s *Service) GetStock(ctx context.Context, actor Actor, productID uuid.UUID) (Stock, error) {
	if actor.ID == uuid.Nil {
		return Stock{}, invalid("actor_id", "is required")
	}

	if productID == uuid.Nil {
		return Stock{}, invalid("product_id", "is required")
	}

	return s.store.GetStock(ctx, productID, actor.ID, actor.IsAdmin)
}
