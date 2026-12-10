package stock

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

func NewStockResponse(l Level) StockResponse {
	return StockResponse{
		ProductID: l.ProductID.String(),
		OnHand:    l.OnHand,
		Reserved:  l.Reserved,
		Available: l.Available,
		UpdatedAt: l.UpdatedAt,
	}
}
