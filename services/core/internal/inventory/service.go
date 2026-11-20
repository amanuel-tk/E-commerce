package inventory

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

type Store interface {
	SetStock(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, isAdmin bool, onHand int) (Stock, error)
	GetStock(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, isAdmin bool) (Stock, error)
	Reserve(ctx context.Context, orderID uuid.UUID, items []Item, ttl time.Duration) (Reservation, bool, error)
	Commit(ctx context.Context, orderID uuid.UUID) error
	Release(ctx context.Context, orderID uuid.UUID) error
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

const (
	defaultTTL  = 15 * time.Minute
	maxTTL      = 24 * time.Hour
	maxLines    = 50
	maxQuantity = 1000
)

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

func mergeItems(items []Item) ([]Item, error) {
	if len(items) == 0 {
		return nil, invalid("items", "must not be empty")
	}

	if len(items) > maxLines {
		return nil, invalid("items", "must not exceed 50 lines")
	}

	totals := make(map[uuid.UUID]int, len(items))

	for _, item := range items {
		if item.ProductID == uuid.Nil {
			return nil, invalid("product_id", "is required")
		}

		if item.Quantity < 1 || item.Quantity > maxQuantity {
			return nil, invalid("quantity", "must be between 1 and 1000")
		}

		totals[item.ProductID] += item.Quantity

		if totals[item.ProductID] > maxQuantity {
			return nil, invalid("quantity", "combined quantity must not exceed 1000 per product")
		}
	}

	merged := make([]Item, 0, len(totals))

	for productID, quantity := range totals {
		merged = append(merged, Item{ProductID: productID, Quantity: quantity})
	}

	return sortedByProduct(merged), nil
}

func (s *Service) Reserve(ctx context.Context, orderID uuid.UUID, items []Item, ttl time.Duration) (Reservation, error) {
	if orderID == uuid.Nil {
		return Reservation{}, invalid("order_id", "is required")
	}

	merged, err := mergeItems(items)
	if err != nil {
		return Reservation{}, err
	}

	if ttl < 0 {
		return Reservation{}, invalid("ttl", "must not be negative")
	}

	if ttl == 0 {
		ttl = defaultTTL
	}

	if ttl > maxTTL {
		return Reservation{}, invalid("ttl", "must not exceed 24 hours")
	}

	reservation, created, err := s.store.Reserve(ctx, orderID, merged, ttl)
	if err != nil {
		return Reservation{}, err
	}

	if created {
		return reservation, nil
	}

	if !slices.Equal(reservation.Items, merged) {
		return Reservation{}, ErrReservationConflict
	}

	switch reservation.Status {
	case StatusCommitted:
		return reservation, nil

	case StatusHeld:
		if !reservation.ExpiresAt.After(time.Now()) {
			return Reservation{}, ErrReservationClosed
		}

		return reservation, nil

	default:
		return Reservation{}, ErrReservationClosed
	}
}

func (s *Service) Commit(ctx context.Context, orderID uuid.UUID) error {
	if orderID == uuid.Nil {
		return invalid("order_id", "is required")
	}

	return s.store.Commit(ctx, orderID)
}
func (s *Service) Release(ctx context.Context, orderID uuid.UUID) error {
	if orderID == uuid.Nil {
		return invalid("order_id", "is required")
	}

	return s.store.Release(ctx, orderID)
}
