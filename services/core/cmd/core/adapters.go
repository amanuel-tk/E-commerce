package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/amanuel-tk/E-commerce/services/core/internal/inventory"
	"github.com/amanuel-tk/E-commerce/services/core/internal/order"
	"github.com/amanuel-tk/E-commerce/services/core/internal/stock"
)

type orderInventory struct{ svc *inventory.Service }

func (a orderInventory) Reserve(ctx context.Context, orderID uuid.UUID, items []order.StockItem, ttl time.Duration) error {
	in := make([]inventory.Item, len(items))
	for i, it := range items {
		in[i] = inventory.Item{ProductID: it.ProductID, Quantity: it.Quantity}
	}
	if _, err := a.svc.Reserve(ctx, orderID, in, ttl); err != nil {
		if errors.Is(err, inventory.ErrInsufficientStock) {
			return fmt.Errorf("%w: %v", order.ErrOutOfStock, err)
		}
		return err
	}
	return nil
}

func (a orderInventory) Commit(ctx context.Context, orderID uuid.UUID) error {
	return a.svc.Commit(ctx, orderID)
}

func (a orderInventory) Release(ctx context.Context, orderID uuid.UUID) error {
	return a.svc.Release(ctx, orderID)
}

type stockInventory struct{ svc *inventory.Service }

func (a stockInventory) SetStock(ctx context.Context, productID uuid.UUID, onHand int) (stock.Level, error) {
	s, err := a.svc.SetStock(ctx, productID, onHand)
	if err != nil {
		return stock.Level{}, mapStockErr(err)
	}
	return toLevel(s), nil
}

func (a stockInventory) GetStock(ctx context.Context, productID uuid.UUID) (stock.Level, error) {
	s, err := a.svc.GetStock(ctx, productID)
	if err != nil {
		return stock.Level{}, mapStockErr(err)
	}
	return toLevel(s), nil
}

func toLevel(s inventory.Stock) stock.Level {
	return stock.Level{
		ProductID: s.ProductID,
		OnHand:    s.OnHand,
		Reserved:  s.Reserved,
		Available: s.Available(),
		UpdatedAt: s.UpdatedAt,
	}
}

func mapStockErr(err error) error {
	switch {
	case errors.Is(err, inventory.ErrNotFound):
		return stock.ErrNotFound
	case errors.Is(err, inventory.ErrStockTooLow):
		return stock.ErrStockTooLow
	}
	return err
}
