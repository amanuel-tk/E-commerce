package inventory

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("not found")

	ErrStockTooLow = errors.New("stock cannot go below zero or below the reserved quantity")
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

func invalid(field, message string) error {
	return &ValidationError{
		Field:   field,
		Message: message,
	}
}

var (
	ErrInsufficientStock = errors.New("insufficient stock")

	ErrReservationNotFound = errors.New("reservation not found")

	ErrReservationClosed = errors.New("reservation was released or expired")

	ErrReservationConflict = errors.New("order id was already used with different items")
)

type InsufficientStockError struct {
	ProductIDs []uuid.UUID
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("insufficient stock for products %v", e.ProductIDs)
}

func (e *InsufficientStockError) Unwrap() error {
	return ErrInsufficientStock
}
