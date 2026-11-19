package inventory

import (
	"bytes"
	"slices"
	"time"

	"github.com/google/uuid"
)

type Actor struct {
	ID      uuid.UUID
	IsAdmin bool
}

type Stock struct {
	ProductID uuid.UUID
	OnHand    int
	Reserved  int
	UpdatedAt time.Time
}

func (s Stock) Available() int {
	return s.OnHand - s.Reserved
}

type ReservationStatus string

const (
	StatusHeld      ReservationStatus = "held"
	StatusCommitted ReservationStatus = "committed"
	StatusReleased  ReservationStatus = "released"
	StatusExpired   ReservationStatus = "expired"
)

type Item struct {
	ProductID uuid.UUID
	Quantity  int
}

type Reservation struct {
	ID        uuid.UUID
	OrderID   uuid.UUID
	Status    ReservationStatus
	ExpiresAt time.Time
	CreatedAt time.Time
	Items     []Item
}

func sortedByProduct(items []Item) []Item {
	result := slices.Clone(items)

	slices.SortFunc(result, func(a, b Item) int {
		return bytes.Compare(a.ProductID[:], b.ProductID[:])
	})

	return result
}
