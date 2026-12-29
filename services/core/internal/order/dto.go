package order

import "time"

type CheckoutRequest struct {
	Provider string         `json:"provider"`
	Items    []CheckoutItem `json:"items"`
}

type CheckoutItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

type OrderItemResponse struct {
	ProductID      string `json:"product_id"`
	SellerID       string `json:"seller_id"`
	Name           string `json:"name"`
	UnitPriceMinor int64  `json:"unit_price_minor"`
	Quantity       int    `json:"quantity"`
}

type OrderResponse struct {
	ID         string              `json:"id"`
	Status     string              `json:"status"`
	TotalMinor int64               `json:"total_minor"`
	Currency   string              `json:"currency"`
	Items      []OrderItemResponse `json:"items,omitempty"`
	CreatedAt  time.Time           `json:"created_at"`
	UpdatedAt  time.Time           `json:"updated_at"`
}

type CheckoutResponse struct {
	Order      OrderResponse `json:"order"`
	PaymentURL string        `json:"payment_url,omitempty"`
}

type ListResponse struct {
	Orders []OrderResponse `json:"orders"`
}

func toResponse(o Order) OrderResponse {
	items := make([]OrderItemResponse, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, OrderItemResponse{
			ProductID:      it.ProductID.String(),
			SellerID:       it.SellerID.String(),
			Name:           it.Name,
			UnitPriceMinor: it.UnitPriceMinor,
			Quantity:       it.Quantity,
		})
	}
	return OrderResponse{
		ID:         o.ID.String(),
		Status:     string(o.Status),
		TotalMinor: o.TotalMinor,
		Currency:   o.Currency,
		Items:      items,
		CreatedAt:  o.CreatedAt,
		UpdatedAt:  o.UpdatedAt,
	}
}
