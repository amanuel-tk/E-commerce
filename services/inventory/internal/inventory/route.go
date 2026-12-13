package inventory

// import (
// 	"net/http"

// 	"github.com/go-chi/chi/v5"
// )

// func (h *Handler) RegisterRoutes(r chi.Router, authn func(http.Handler) http.Handler) {
// 	r.Group(func(r chi.Router) {
// 		r.Use(authn)

// 		r.Put("/stock/{product_id}", h.SetStock)
// 		r.Get("/stock/{product_id}", h.GetStock)
// 	})
// }
