package inventoryclient

import (
	"context"
	"fmt"
	"math"

	inventoryv1 "github.com/amanuel-tk/E-commerce/proto/inventory/v1"
	"github.com/amanuel-tk/E-commerce/services/core/internal/stock"

	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type Client struct {
	client inventoryv1.InventoryServiceClient
}

func NewClient(conn grpc.ClientConnInterface) *Client {
	return &Client{
		client: inventoryv1.NewInventoryServiceClient(conn),
	}
}

func (c *Client) SetStock(ctx context.Context, productID uuid.UUID, onHand int) (stock.Level, error) {
	if onHand < 0 || onHand > math.MaxInt32 {
		return stock.Level{}, fmt.Errorf("invalid onHand value: %d", onHand)
	}
	quantity := int32(onHand)
	req := &inventoryv1.SetStockRequest{
		ProductId: productID.String(),
		OnHand:    &quantity,
	}

	resp, err := c.client.SetStock(ctx, req)
	if err != nil {
		return stock.Level{}, fmt.Errorf("failed to set stock: %w", err)
	}

	return toStockLevel(resp.GetStock())

}

func (c *Client) GetStock(ctx context.Context, productID uuid.UUID) (stock.Level, error) {
	req := &inventoryv1.GetStockRequest{
		ProductId: productID.String(),
	}
	resp, err := c.client.GetStock(ctx, req)
	if err != nil {
		return stock.Level{}, fmt.Errorf("failed to get stock: %w", err)
	}

	return toStockLevel(resp.GetStock())
}

func toStockLevel(s *inventoryv1.Stock) (stock.Level, error) {
	if s == nil {
		return stock.Level{}, fmt.Errorf("missing stock response")
	}

	productID, err := uuid.Parse(s.GetProductId())

	if err != nil || productID == uuid.Nil {
		return stock.Level{}, fmt.Errorf("invalid product_id in stock response")
	}
	if err := s.GetUpdatedAt().CheckValid(); err != nil {
		return stock.Level{}, fmt.Errorf("invalid update_at: %w", err)
	}

	return stock.Level{
		ProductID: productID,
		OnHand:    int(s.GetOnHand()),
		Reserved:  int(s.GetReserved()),
		Available: int(s.GetAvailable()),
		UpdatedAt: s.GetUpdatedAt().AsTime(),
	}, nil
}
