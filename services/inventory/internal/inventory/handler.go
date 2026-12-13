package inventory

// import (
// 	"errors"
// 	"log/slog"
// 	"net/http"

// 	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
// 	"github.com/amanuel-tk/E-commerce/services/core/internal/user"
// 	"github.com/go-chi/chi/v5"
// 	"github.com/google/uuid"
// )

// type Handler struct {
// 	svc *Service
// 	log *slog.Logger
// }

// func NewHandler(svc *Service, log *slog.Logger) *Handler {
// 	return &Handler{
// 		svc: svc,
// 		log: log,
// 	}
// }

// func (h *Handler) SetStock(w http.ResponseWriter, r *http.Request) {
// 	authUser, ok := user.AuthUserFrom(r.Context())
// 	if !ok || authUser.ID == uuid.Nil {
// 		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
// 		return
// 	}

// 	productID, err := uuid.Parse(
// 		chi.URLParam(r, "product_id"),
// 	)
// 	if err != nil || productID == uuid.Nil {
// 		h.writeError(w, r, invalid("product_id", "must be a valid nonzero UUID"))
// 		return
// 	}

// 	var req SetStockRequest

// 	if !httpx.DecodeJson(w, r, &req) {
// 		return
// 	}

// 	if req.OnHand == nil {
// 		h.writeError(w, r, invalid("on_hand", "is required"))
// 		return
// 	}

// 	actor := Actor{
// 		ID: authUser.ID,
// 	}

// 	for _, role := range authUser.Roles {
// 		if role == user.RoleAdmin {
// 			actor.IsAdmin = true
// 			break
// 		}
// 	}

// 	stock, err := h.svc.SetStock(r.Context(), actor, productID, *req.OnHand)
// 	if err != nil {
// 		h.writeError(w, r, err)
// 		return
// 	}

// 	httpx.WriteJSON(w, http.StatusOK, NewStockResponse(stock))
// }

// func (h *Handler) GetStock(w http.ResponseWriter, r *http.Request) {
// 	authUser, ok := user.AuthUserFrom(r.Context())
// 	if !ok || authUser.ID == uuid.Nil {
// 		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
// 		return
// 	}

// 	productID, err := uuid.Parse(
// 		chi.URLParam(r, "product_id"),
// 	)
// 	if err != nil || productID == uuid.Nil {
// 		h.writeError(w, r, invalid("product_id", "must be a valid nonzero UUID"))
// 		return
// 	}

// 	actor := Actor{
// 		ID: authUser.ID,
// 	}

// 	for _, role := range authUser.Roles {
// 		if role == user.RoleAdmin {
// 			actor.IsAdmin = true
// 			break
// 		}
// 	}

// 	stock, err := h.svc.GetStock(r.Context(), actor, productID)
// 	if err != nil {
// 		h.writeError(w, r, err)
// 		return
// 	}

// 	httpx.WriteJSON(w, http.StatusOK, NewStockResponse(stock))
// }

// func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
// 	var validationErr *ValidationError

// 	switch {
// 	case errors.As(err, &validationErr):
// 		httpx.WriteError(w, http.StatusUnprocessableEntity, validationErr.Error())

// 	case errors.Is(err, ErrNotFound):
// 		httpx.WriteError(w, http.StatusNotFound, "not found")

// 	case errors.Is(err, ErrStockTooLow):
// 		httpx.WriteError(w, http.StatusConflict, ErrStockTooLow.Error())

// 	default:
// 		h.log.ErrorContext(r.Context(), "inventory request failed", "err", err)

// 		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
// 	}
// }
