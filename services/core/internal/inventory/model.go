package inventory

import (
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
