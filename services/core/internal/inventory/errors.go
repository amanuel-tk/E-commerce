package inventory

import "errors"

var (
	ErrNotFound = errors.New("not found")

	ErrStockTooLow = errors.New(
		"stock cannot go below zero or below the reserved quantity",
	)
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
