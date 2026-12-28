package order

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/amanuel-tk/E-commerce/services/core/internal/catalog"
	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
)

const (
	maxLines     = 50
	maxQuantity  = 100
	maxKeyLen    = 128
	defaultTTL   = 15 * time.Minute
	defaultLimit = 20
	maxListLimit = 100
)

type Store interface {
	CreateWithItems(ctx context.Context, o Order) (Order, bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (Order, error)
	GetByUserKey(ctx context.Context, userID uuid.UUID, key string) (Order, error)
	ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Order, error)
	Transition(ctx context.Context, id uuid.UUID, from []Status, to Status) (bool, error)
	ListUnfinishedPayments(ctx context.Context, after uuid.UUID, limit int) ([]Order, error)
}

type Config struct {
	ReserveTTL time.Duration
}

type Service struct {
	store     Store
	catalog   *catalog.Service
	inventory Inventory
	payments  PaymentGateway
	ttl       time.Duration
	log       *slog.Logger
}

func NewService(store Store, cat *catalog.Service, inv Inventory, pay PaymentGateway, cfg Config, log *slog.Logger) *Service {
	ttl := cfg.ReserveTTL
	if ttl <= 0 {
		ttl = defaultTTL
	}
	return &Service{store: store, catalog: cat, inventory: inv, payments: pay, ttl: ttl, log: log}
}

type ItemInput struct {
	ProductID uuid.UUID
	Quantity  int
}

type CheckoutResult struct {
	Order      Order
	PaymentURL string
}

func (s *Service) Checkout(ctx context.Context, userID uuid.UUID, key string, input []ItemInput, provider string) (CheckoutResult, error) {
	key = strings.TrimSpace(key)

	if key == "" {
		return CheckoutResult{}, ErrMissingIdempotencyKey
	}

	if len(key) > maxKeyLen {
		return CheckoutResult{}, fmt.Errorf("%w: Idempotency-Key is longer than %d", ErrInvalidRequest, maxKeyLen)
	}

	provider = strings.ToLower(strings.TrimSpace(provider))

	switch provider {
	case "fake", "chapa":
		// Recognized provider.
	default:
		return CheckoutResult{}, fmt.Errorf("%w: unsupported payment provider", ErrInvalidRequest)
	}

	items, err := mergeItems(input)
	if err != nil {
		return CheckoutResult{}, err
	}

	existing, err := s.store.GetByUserKey(ctx, userID, key)

	switch {
	case err == nil:
		return s.replay(ctx, existing, items, provider)

	case !errors.Is(err, ErrNotFound):
		return CheckoutResult{}, fmt.Errorf(
			"find order by key: %w", err,
		)
	}

	lines, total, currency, err := s.price(ctx, userID, items)
	if err != nil {
		return CheckoutResult{}, err
	}

	o, created, err := s.store.CreateWithItems(ctx, Order{
		UserID:          userID,
		TotalMinor:      total,
		Currency:        currency,
		IdempotencyKey:  key,
		Items:           lines,
		PaymentProvider: provider,
	})
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("create order: %w", err)
	}

	if !created {
		return s.replay(ctx, o, items, provider)
	}

	return s.continueCheckout(ctx, o)
}

func (s *Service) continueCheckout(ctx context.Context, o Order) (CheckoutResult, error) {
	if o.Status != StatusPending && o.Status != StatusAwaitingPayment {
		return CheckoutResult{Order: o}, nil
	}

	items := make([]StockItem, len(o.Items))

	for i, item := range o.Items {
		items[i] = StockItem{
			ProductID: item.ProductID,
			Quantity:  item.Quantity,
		}
	}

	if err := s.inventory.Reserve(ctx, o.ID, items, s.ttl); err != nil {
		switch {
		case errors.Is(err, ErrOutOfStock), errors.Is(err, ErrInvalidRequest), errors.Is(err, ErrReservationClosed):
			if o.Status == StatusPending {
				s.moveAfterFailure(ctx, o.ID, StatusRejected, false)
			}
		default:
			s.log.WarnContext(ctx, "reservation outcome uncertain", "order_id", o.ID, "err", err)
		}

		return CheckoutResult{}, fmt.Errorf("reserve stock: %w", err)
	}

	if o.Status == StatusPending {
		_, err := s.store.Transition(ctx, o.ID, []Status{StatusPending}, StatusAwaitingPayment)
		if err != nil {
			return CheckoutResult{}, fmt.Errorf(
				"set awaiting_payment: %w", err,
			)
		}
	}

	o, err := s.store.GetByID(ctx, o.ID)
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("reload order: %w", err)
	}

	if o.Status != StatusAwaitingPayment {
		return CheckoutResult{Order: o}, nil
	}

	pay, err := s.payments.CreatePayment(ctx, o.ID, o.TotalMinor, o.Currency, o.PaymentProvider)
	if err != nil {
		return CheckoutResult{}, fmt.Errorf(
			"%w: %v", ErrPaymentUnavailable, err,
		)
	}

	o, err = s.store.GetByID(ctx, o.ID)
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("reload order: %w", err)
	}

	res := CheckoutResult{Order: o}

	if o.Status == StatusAwaitingPayment && pay.Status == payment.StatusPending {
		res.PaymentURL = pay.CheckoutURL
	}

	return res, nil
}

func mergeItems(in []ItemInput) ([]ItemInput, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("%w: items are required", ErrInvalidRequest)
	}
	if len(in) > maxLines {
		return nil, fmt.Errorf("%w: at most %d items", ErrInvalidRequest, maxLines)
	}

	qty := make(map[uuid.UUID]int, len(in))
	for _, it := range in {
		if it.ProductID == uuid.Nil {
			return nil, fmt.Errorf("%w: product_id is required", ErrInvalidRequest)
		}
		if it.Quantity < 1 || it.Quantity > maxQuantity {
			return nil, fmt.Errorf("%w: quantity must be between 1 and %d", ErrInvalidRequest, maxQuantity)
		}
		qty[it.ProductID] += it.Quantity
		if qty[it.ProductID] > maxQuantity {
			return nil, fmt.Errorf("%w: quantity must be between 1 and %d", ErrInvalidRequest, maxQuantity)
		}
	}

	out := make([]ItemInput, 0, len(qty))
	for id, q := range qty {
		out = append(out, ItemInput{ProductID: id, Quantity: q})
	}
	slices.SortFunc(out, func(a, b ItemInput) int {
		return strings.Compare(a.ProductID.String(), b.ProductID.String())
	})
	return out, nil
}

func (s *Service) replay(ctx context.Context, existing Order, items []ItemInput, provider string) (CheckoutResult, error) {

	if !sameItems(existing.Items, items) || existing.PaymentProvider != provider {
		return CheckoutResult{}, ErrIdempotencyConflict
	}

	switch existing.Status {
	case StatusPending, StatusAwaitingPayment:
		return s.continueCheckout(ctx, existing)

	default:
		return CheckoutResult{
			Order: existing,
		}, nil
	}
}

func sameItems(saved []OrderItem, want []ItemInput) bool {
	if len(saved) != len(want) {
		return false
	}
	byID := make(map[uuid.UUID]int, len(saved))
	for _, it := range saved {
		byID[it.ProductID] = it.Quantity
	}
	for _, w := range want {
		if q, ok := byID[w.ProductID]; !ok || q != w.Quantity {
			return false
		}
	}
	return true
}

func (s *Service) price(ctx context.Context, userID uuid.UUID, items []ItemInput) ([]OrderItem, int64, string, error) {
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = it.ProductID
	}

	products, err := s.catalog.GetProductsByIDs(ctx, ids)
	if err != nil {
		return nil, 0, "", fmt.Errorf("load products: %w", err)
	}
	byID := make(map[uuid.UUID]catalog.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}

	var (
		lines    = make([]OrderItem, 0, len(items))
		total    int64
		currency string
	)
	for _, it := range items {
		p, ok := byID[it.ProductID]
		if !ok {
			return nil, 0, "", fmt.Errorf("%w: %s", ErrProductNotFound, it.ProductID)
		}
		if p.Status != catalog.StatusActive {
			return nil, 0, "", fmt.Errorf("%w: %s", ErrProductInactive, it.ProductID)
		}

		var seller uuid.UUID
		if p.OwnerID != nil {
			seller = *p.OwnerID
		}
		if seller == userID {
			return nil, 0, "", ErrOwnProduct
		}

		cur := strings.ToUpper(p.Currency)
		if currency == "" {
			currency = cur
		} else if cur != currency {
			return nil, 0, "", ErrMixedCurrency
		}

		if p.PriceMinor < 0 {
			return nil, 0, "", fmt.Errorf("%w: bad price for product %s", ErrInvalidRequest, p.ID)
		}
		qty := int64(it.Quantity)
		if p.PriceMinor > 0 && qty > math.MaxInt64/p.PriceMinor {
			return nil, 0, "", fmt.Errorf("%w: total is too large", ErrInvalidRequest)
		}
		line := p.PriceMinor * qty
		if line > math.MaxInt64-total {
			return nil, 0, "", fmt.Errorf("%w: total is too large", ErrInvalidRequest)
		}
		total += line

		lines = append(lines, OrderItem{
			ProductID:      p.ID,
			SellerID:       seller,
			Name:           p.Name,
			UnitPriceMinor: p.PriceMinor,
			Quantity:       it.Quantity,
		})
	}
	return lines, total, currency, nil
}

func (s *Service) moveAfterFailure(ctx context.Context, orderID uuid.UUID, to Status, release bool) {
	bg := context.WithoutCancel(ctx)
	changed, err := s.store.Transition(bg, orderID, []Status{StatusPending}, to)
	if err != nil {
		s.log.ErrorContext(bg, "move order after failure", "order_id", orderID, "to", to, "err", err)
		return
	}
	if changed && release {
		if err := s.inventory.Release(bg, orderID); err != nil {
			s.log.ErrorContext(bg, "release stock after failure", "order_id", orderID, "err", err)
		}
	}
}

func (s *Service) HandlePaymentResult(ctx context.Context, orderID uuid.UUID, succeeded bool) error {

	o, err := s.store.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}

	if succeeded {

		if o.Status == StatusConfirmed || o.Status == StatusRefundRequired {
			return nil
		}

		if o.Status == StatusCancelled || o.Status == StatusRejected {

			_, err := s.store.Transition(ctx, orderID, []Status{o.Status}, StatusRefundRequired)
			return err
		}

		if o.Status == StatusPending || o.Status == StatusAwaitingPayment {

			_, err := s.store.Transition(ctx, orderID, []Status{
				StatusPending,
				StatusAwaitingPayment,
			},
				StatusPaymentReceived,
			)
			if err != nil {
				return fmt.Errorf("record payment received: %w", err)
			}
		}

		o, err = s.store.GetByID(ctx, orderID)
		if err != nil {
			return fmt.Errorf("reload order: %w", err)
		}

		if o.Status != StatusPaymentReceived {
			return nil
		}

		if err := s.inventory.Commit(ctx, orderID); err != nil {

			if errors.Is(err, ErrReservationClosed) {
				_, transitionErr := s.store.Transition(ctx, orderID, []Status{StatusPaymentReceived}, StatusRefundRequired)
				if transitionErr != nil {
					return fmt.Errorf("mark refund required: %w", transitionErr)
				}

				s.log.WarnContext(ctx, "paid order requires refund", "order_id", orderID)

				return nil
			}

			return fmt.Errorf("commit stock: %w", err)
		}

		_, err = s.store.Transition(ctx, orderID, []Status{StatusPaymentReceived}, StatusConfirmed)
		if err != nil {
			return fmt.Errorf("confirm order: %w", err)
		}

		return nil
	}

	if o.Status != StatusPending && o.Status != StatusAwaitingPayment {
		return nil
	}

	if err := s.inventory.Release(ctx, orderID); err != nil {
		return fmt.Errorf("release stock: %w", err)
	}

	_, err = s.store.Transition(ctx, orderID, []Status{StatusPending, StatusAwaitingPayment}, StatusCancelled)

	if err != nil {
		return fmt.Errorf("cancel order: %w", err)
	}

	return nil
}

func (s *Service) GetOrder(ctx context.Context, actorID uuid.UUID, isAdmin bool, id uuid.UUID) (Order, error) {
	o, err := s.store.GetByID(ctx, id)
	if err != nil {
		return Order{}, err
	}
	if !isAdmin && o.UserID != actorID {
		return Order{}, ErrNotFound
	}
	return o, nil
}
func (s *Service) ListOrders(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Order, error) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if offset < 0 {
		offset = 0
	}
	return s.store.ListByUser(ctx, userID, limit, offset)
}
