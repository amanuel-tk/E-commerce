package order

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/amanuel-tk/E-commerce/services/core/internal/user"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func authFrom(r *http.Request) (userID uuid.UUID, isAdmin bool, ok bool) {
	au, ok := user.AuthUserFrom(r.Context())
	if !ok || au.ID == uuid.Nil {
		return uuid.Nil, false, false
	}
	for _, role := range au.Roles {
		if role == user.RoleAdmin {
			isAdmin = true
			break
		}
	}
	return au.ID, isAdmin, true
}

func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := authFrom(r)
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CheckoutRequest
	if !httpx.DecodeJson(w, r, &req) {
		return
	}

	items := make([]ItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		pid, err := uuid.Parse(it.ProductID)
		if err != nil {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid product_id")
			return
		}
		items = append(items, ItemInput{ProductID: pid, Quantity: it.Quantity})
	}

	res, err := h.svc.Checkout(r.Context(), userID, r.Header.Get("Idempotency-Key"), items, req.Provider)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, CheckoutResponse{
		Order:      toResponse(res.Order),
		PaymentURL: res.PaymentURL,
	})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, isAdmin, ok := authFrom(r)
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	o, err := h.svc.GetOrder(r.Context(), userID, isAdmin, id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(o))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := authFrom(r)
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	orders, err := h.svc.ListOrders(r.Context(), userID, limit, offset)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	resp := ListResponse{Orders: make([]OrderResponse, 0, len(orders))}
	for _, o := range orders {
		resp.Orders = append(resp.Orders, toResponse(o))
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrMissingIdempotencyKey):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrInvalidRequest),
		errors.Is(err, ErrProductNotFound),
		errors.Is(err, ErrProductInactive),
		errors.Is(err, ErrOwnProduct),
		errors.Is(err, ErrMixedCurrency):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())

	case errors.Is(err, ErrOutOfStock),
		errors.Is(err, ErrIdempotencyConflict):
		httpx.WriteError(w, http.StatusConflict, err.Error())

	case errors.Is(err, ErrReservationClosed):
		httpx.WriteError(w, http.StatusConflict, "reservation expired or released")

	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not found")

	case errors.Is(err, ErrInventoryUnavailable):
		h.log.ErrorContext(r.Context(), "inventory unavailable", "err", err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "inventory service unavailable")

	case errors.Is(err, ErrInventoryTimeout):
		h.log.ErrorContext(r.Context(), "inventory timeout", "err", err)
		httpx.WriteError(w, http.StatusGatewayTimeout, "inventory service timeout")

	case errors.Is(err, ErrPaymentUnavailable):
		h.log.ErrorContext(r.Context(), "payment unavailable", "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "payment is unavailable, try again later")

	default:
		h.log.ErrorContext(r.Context(), "unhandled error", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
