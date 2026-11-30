package payment

import (
	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/{ref}", h.get)
	r.Post("/{ref}/succeed", h.succeed)
	r.Post("/{ref}/fail", h.fail)
}
