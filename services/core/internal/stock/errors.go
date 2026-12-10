package stock

import "errors"

var (
	ErrInvalid     = errors.New("invalid request")
	ErrNotFound    = errors.New("not found")
	ErrStockTooLow = errors.New("stock cannot be lower than the reserved amount")
)
