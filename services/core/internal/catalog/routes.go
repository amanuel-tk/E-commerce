package catalog

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router, authn func(http.Handler) http.Handler, requireAdmin func(http.Handler) http.Handler) {
	r.Get("/categories", h.ListCategories)
	r.Group(func(r chi.Router) {
		r.Use(authn, requireAdmin)

		r.Post("/admin/categories", h.CreateCategory)
		r.Patch("/admin/categories/{id}", h.UpdateCategory)

		r.Post("/admin/products", h.CreateProduct)

	})
}
