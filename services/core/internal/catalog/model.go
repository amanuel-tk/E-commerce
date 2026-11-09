package catalog

import (
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusDraft    Status = "draft"
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusActive, StatusArchived:
		return true
	}
	return false
}

type Category struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Product struct {
	ID          uuid.UUID
	OwnerID     *uuid.UUID
	SKU         string
	Name        string
	Description string
	PriceMinor  int64
	Currency    string
	CategoryID  uuid.UUID
	Status      Status
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ProductPatch struct {
	Name        *string
	Description *string
	PriceMinor  *int64
	Currency    *string
	CategoryID  *uuid.UUID
	Status      *Status
}

func (p ProductPatch) IsEmpty() bool {
	return p.Name == nil && p.Description == nil && p.PriceMinor == nil &&
		p.Currency == nil && p.CategoryID == nil && p.Status == nil
}

type ListFilter struct {
	OwnerID      *uuid.UUID
	CategorySlug string
	Status       Status
	Limit        int
	Offset       int
}

type ProductPage struct {
	Items  []Product
	Total  int
	Limit  int
	Offset int
}
