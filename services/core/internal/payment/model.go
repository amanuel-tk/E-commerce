package payment

import (
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

type Payment struct {
	ID          uuid.UUID
	OrderID     uuid.UUID // only an id. payment never imports the order package.
	Provider    string
	ProviderRef string
	CheckoutURL string
	AmountMinor int64 // money in minor units (cents). Never float.
	Currency    string
	Status      Status
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
