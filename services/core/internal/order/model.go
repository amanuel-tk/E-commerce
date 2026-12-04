package order

import (
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending         Status = "pending"
	StatusAwaitingPayment Status = "awaiting_payment"
	StatusConfirmed       Status = "confirmed"
	StatusCancelled       Status = "cancelled"
	StatusRejected        Status = "rejected"
)

type OrderItem struct {
	ProductID      uuid.UUID
	SellerID       uuid.UUID
	Name           string
	UnitPriceMinor int64
	Quantity       int
}

type Order struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Status         Status
	TotalMinor     int64
	Currency       string
	IdempotencyKey string
	Items          []OrderItem
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
