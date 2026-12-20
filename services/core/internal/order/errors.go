package order

import "errors"

var (
	ErrNotFound              = errors.New("order: not found")
	ErrInvalidRequest        = errors.New("invalid request")
	ErrMissingIdempotencyKey = errors.New("order: Idempotency-Key header is required")
	ErrIdempotencyConflict   = errors.New("order: idempotency key was used with a different request")
	ErrProductNotFound       = errors.New("order: product not found")
	ErrProductInactive       = errors.New("order: product is not available")
	ErrOwnProduct            = errors.New("order: you cannot buy your own product")
	ErrMixedCurrency         = errors.New("order: all products must use the same currency")
	ErrOutOfStock            = errors.New("order: not enough stock")
	ErrPaymentUnavailable    = errors.New("order: payment is unavailable")
	ErrReservationClosed     = errors.New("order: reservation expired or released")

	ErrInventoryUnavailable = errors.New("order: inventory service unavailable")
	ErrInventoryTimeout     = errors.New("order: inventory service timeout")
)
