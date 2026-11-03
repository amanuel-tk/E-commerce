package catalog

import "errors"

var (
	ErrNotFound         = errors.New("not found")
	ErrSkuTaken         = errors.New("sku already exists")
	ErrCategoryTaken    = errors.New("category name or slug already exists")
	ErrCategoryNotFound = errors.New("category does not exist")
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

func invalid(field, msg string) error { return &ValidationError{Field: field, Message: msg} }
