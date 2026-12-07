package order

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router, authn func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authn)
		r.Post("/checkout", h.Checkout)
		r.Get("/orders/{id}", h.Get)
		r.Get("/orders", h.List)
	})
}
