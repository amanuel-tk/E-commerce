package inventoryclient

import (
	"context"
	"fmt"
	"math"
	"time"

	inventoryv1 "github.com/amanuel-tk/E-commerce/proto/inventory/v1"
	"github.com/amanuel-tk/E-commerce/services/core/internal/order"
	"github.com/amanuel-tk/E-commerce/services/core/internal/stock"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/durationpb"
)

type Client struct {
	client  inventoryv1.InventoryServiceClient
	timeout time.Duration
}

var (
	_ stock.Inventory = (*Client)(nil)
	_ order.Inventory = (*Client)(nil)
)

func NewClient(conn grpc.ClientConnInterface, timeout time.Duration) *Client {
	return &Client{
		client:  inventoryv1.NewInventoryServiceClient(conn),
		timeout: timeout,
	}
}

func (c *Client) SetStock(ctx context.Context, productID uuid.UUID, onHand int) (stock.Level, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if onHand < 0 || onHand > math.MaxInt32 {
		return stock.Level{}, fmt.Errorf("%w: invalid on_hand: %d", stock.ErrInvalid, onHand)
	}
	quantity := int32(onHand)
	req := &inventoryv1.SetStockRequest{
		ProductId: productID.String(),
		OnHand:    &quantity,
	}

	resp, err := c.client.SetStock(ctx, req)
	if err != nil {
		return stock.Level{}, mapStockError(err)
	}

	return toStockLevel(resp.GetStock())

}

func (c *Client) GetStock(ctx context.Context, productID uuid.UUID) (stock.Level, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req := &inventoryv1.GetStockRequest{
		ProductId: productID.String(),
	}
	resp, err := c.client.GetStock(ctx, req)
	if err != nil {
		return stock.Level{}, mapStockError(err)
	}

	return toStockLevel(resp.GetStock())
}

func (c *Client) Reserve(ctx context.Context, orderID uuid.UUID, items []order.StockItem, ttl time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	protoItems := make([]*inventoryv1.Item, len(items))

	for i, item := range items {
		if item.Quantity <= 0 || item.Quantity > math.MaxInt32 {
			return fmt.Errorf("%w: invalid quantity: %d", order.ErrInvalidRequest, item.Quantity)
		}

		protoItems[i] = &inventoryv1.Item{
			ProductId: item.ProductID.String(),
			Quantity:  int32(item.Quantity),
		}
	}

	req := &inventoryv1.ReserveRequest{
		OrderId: orderID.String(),
		Items:   protoItems,
		Ttl:     durationpb.New(ttl),
	}

	resp, err := c.client.Reserve(ctx, req)
	if err != nil {
		return mapOrderError(err)
	}

	reservation := resp.GetReservation()
	if reservation == nil {
		return fmt.Errorf("missing reservation response")
	}

	switch reservation.GetStatus() {
	case "held":
		return nil

	case "expired", "released":
		return order.ErrReservationClosed

	default:
		return fmt.Errorf(
			"unexpected reservation status: %q",
			reservation.GetStatus(),
		)
	}
}

func (c *Client) Commit(ctx context.Context, orderID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_, err := c.client.Commit(ctx, &inventoryv1.CommitRequest{
		OrderId: orderID.String(),
	})
	if err != nil {
		return mapOrderError(err)
	}

	return nil
}

func (c *Client) Release(ctx context.Context, orderID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_, err := c.client.Release(ctx, &inventoryv1.ReleaseRequest{
		OrderId: orderID.String(),
	})
	if err != nil {
		return mapOrderError(err)
	}

	return nil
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
