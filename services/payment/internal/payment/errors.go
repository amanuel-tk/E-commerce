package payment

import "errors"

var (
	ErrNotFound                  = errors.New("payment: not found")
	ErrInvalidAmount             = errors.New("payment: amount must be >= 0")
	ErrInvalidCurrency           = errors.New("payment: currency must be 3 letters, like USD")
	ErrPaymentConflict           = errors.New("payment: order already has a payment with different amount or currency")
	ErrProvider                  = errors.New("payment: provider error")
	ErrInvalidProvider           = errors.New("invalid or unsupported payment provider")
	ErrManualTransitionForbidden = errors.New("manual payment transition is only allowed for fake payments")
)
