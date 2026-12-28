package paymentclient

import (
	"context"
	"fmt"
	"time"

	paymentv1 "github.com/amanuel-tk/E-commerce/proto/payment/v1"
	"github.com/amanuel-tk/E-commerce/services/core/internal/order"
	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type Client struct {
	client  paymentv1.PaymentServiceClient
	timeout time.Duration
}

var _ order.PaymentGateway = (*Client)(nil)
var _ payment.HTTPGateway = (*Client)(nil)

func NewClient(conn grpc.ClientConnInterface, timeout time.Duration) *Client {
	return &Client{
		client:  paymentv1.NewPaymentServiceClient(conn),
		timeout: timeout,
	}
}

func (c *Client) CreatePayment(ctx context.Context, orderID uuid.UUID, amountMinor int64, currency string, providerName string) (payment.Payment, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &paymentv1.CreatePaymentRequest{
		OrderId:     orderID.String(),
		AmountMinor: amountMinor,
		Currency:    currency,
		Provider:    providerName,
	}

	resp, err := c.client.CreatePayment(ctx, req)
	if err != nil {
		return payment.Payment{}, mapPaymentError(err)
	}

	return toPayment(resp.GetPayment())

}

func (c *Client) GetByOrderID(ctx context.Context, orderID uuid.UUID) (payment.Payment, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &paymentv1.GetPaymentByOrderIdRequest{
		OrderId: orderID.String(),
	}

	resp, err := c.client.GetPaymentByOrderId(ctx, req)
	if err != nil {
		return payment.Payment{}, mapPaymentError(err)
	}

	return toPayment(resp.GetPayment())
}

func (c *Client) GetByProviderRef(ctx context.Context, providerRef string) (payment.Payment, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &paymentv1.GetPaymentByProviderRefRequest{
		ProviderRef: providerRef,
	}

	resp, err := c.client.GetPaymentByProviderRef(ctx, req)
	if err != nil {
		return payment.Payment{}, mapPaymentError(err)
	}

	return toPayment(resp.GetPayment())
}

func (c *Client) MarkSucceeded(ctx context.Context, paymentID uuid.UUID) (bool, uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &paymentv1.MarkSucceededRequest{
		PaymentId: paymentID.String(),
	}

	resp, err := c.client.MarkSucceeded(ctx, req)
	if err != nil {
		return false, uuid.Nil, mapPaymentError(err)
	}

	orderID, err := uuid.Parse(resp.GetOrderId())
	if err != nil || orderID == uuid.Nil {
		return false, uuid.Nil, fmt.Errorf("invalid order_id in payment response")
	}

	return resp.GetChanged(), orderID, nil
}

func (c *Client) MarkFailed(ctx context.Context, paymentID uuid.UUID) (bool, uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &paymentv1.MarkFailedRequest{
		PaymentId: paymentID.String(),
	}

	resp, err := c.client.MarkFailed(ctx, req)
	if err != nil {
		return false, uuid.Nil, mapPaymentError(err)
	}

	orderID, err := uuid.Parse(resp.GetOrderId())
	if err != nil || orderID == uuid.Nil {
		return false, uuid.Nil, fmt.Errorf("invalid order_id in payment response")
	}

	return resp.GetChanged(), orderID, nil
}

func toPayment(p *paymentv1.Payment) (payment.Payment, error) {
	if p == nil {
		return payment.Payment{}, fmt.Errorf("missing payment response")
	}

	id, err := uuid.Parse(p.GetId())
	if err != nil || id == uuid.Nil {
		return payment.Payment{}, fmt.Errorf("invalid payment_id in response")
	}

	orderID, err := uuid.Parse(p.GetOrderId())
	if err != nil || orderID == uuid.Nil {
		return payment.Payment{}, fmt.Errorf("invalid order_id in response")
	}

	if err := p.GetCreatedAt().CheckValid(); err != nil {
		return payment.Payment{}, fmt.Errorf("invalid created_at: %w", err)
	}

	if err := p.GetUpdatedAt().CheckValid(); err != nil {
		return payment.Payment{}, fmt.Errorf("invalid updated_at: %w", err)
	}

	return payment.Payment{
		ID:          id,
		OrderID:     orderID,
		Provider:    p.GetProvider(),
		ProviderRef: p.GetProviderRef(),
		CheckoutURL: p.GetCheckoutUrl(),
		AmountMinor: p.GetAmountMinor(),
		Currency:    p.GetCurrency(),
		Status:      payment.Status(p.GetStatus()),
		CreatedAt:   p.GetCreatedAt().AsTime(),
		UpdatedAt:   p.GetUpdatedAt().AsTime(),
	}, nil
}
