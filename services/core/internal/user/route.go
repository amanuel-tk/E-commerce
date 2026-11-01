package user

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router, authn func(http.Handler) http.Handler) {

	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", h.Register)
		r.Post("/login", h.Login)
		r.Post("/refresh", h.Refresh)
		r.Post("/logout", h.Logout)
	})

	r.Group(func(r chi.Router) {
		r.Use(authn)
		r.Get("/me", h.Me)
		r.Patch("/me", h.UpdateMe)

		r.Route("/admin", func(r chi.Router) {

			r.Use(RequireRole(RoleAdmin))
			r.Get("/check", h.AdminCheck)
		})
	})

}
