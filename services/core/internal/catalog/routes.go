package catalog

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router, authn func(http.Handler) http.Handler, requireAdmin func(http.Handler) http.Handler) {

	r.Get("/categories", h.ListCategories)
	r.Get("/products", h.ListProducts)

	r.Group(func(r chi.Router) {
		r.Use(authn, requireAdmin)

		r.Post("/admin/categories", h.CreateCategory)
		r.Patch("/admin/categories/{id}", h.UpdateCategory)

		r.Get("/admin/products", h.AdminListProducts)
		r.Patch("/admin/products/{id}", h.UpdateProduct)
	})

	r.Group(func(r chi.Router) {
		r.Use(authn)

		r.Post("/products", h.CreateProduct)
		r.Get("/me/products", h.ListMyProducts)
		r.Patch("/products/{id}", h.UpdateProduct)
	})
}
