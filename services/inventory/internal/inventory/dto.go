package inventory

import "time"

type SetStockRequest struct {
	OnHand *int `json:"on_hand"`
}

type StockResponse struct {
	ProductID string    `json:"product_id"`
	OnHand    int       `json:"on_hand"`
	Reserved  int       `json:"reserved"`
	Available int       `json:"available"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NewStockResponse(stock Stock) StockResponse {
	return StockResponse{
		ProductID: stock.ProductID.String(),
		OnHand:    stock.OnHand,
		Reserved:  stock.Reserved,
		Available: stock.Available(),
		UpdatedAt: stock.UpdatedAt,
	}
}
