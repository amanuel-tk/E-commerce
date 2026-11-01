package user

import (
	"context"
	"net/http"
	"strings"

	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/google/uuid"
)

type AuthUser struct {
	ID    uuid.UUID
	Roles []Role
}
type ctxKey struct{}

func AuthUserFrom(ctx context.Context) (AuthUser, bool) {

	authUser, ok := ctx.Value(ctxKey{}).(AuthUser)
	return authUser, ok
}

func Authenticate(tm *TokenManager) func(http.Handler) http.Handler {

	return func(next http.Handler) http.Handler {

		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {

				authHeader := r.Header.Get("Authorization")

				parts := strings.Fields(authHeader)
				if len(parts) != 2 ||
					!strings.EqualFold(parts[0], "Bearer") {
					httpx.WriteError(w, http.StatusUnauthorized, "missing bearer token")
					return
				}

				rawToken := parts[1]

				claims, err := tm.Verify(rawToken)

				if err != nil {
					httpx.WriteError(w, http.StatusUnauthorized, "invalid or expired token")
					return
				}

				userID, err := uuid.Parse(claims.Subject)

				if err != nil || userID == uuid.Nil {
					httpx.WriteError(w, http.StatusUnauthorized, "invalid or expired token")
					return
				}

				roles := make([]Role, len(claims.Roles))

				for i, role := range claims.Roles {
					roles[i] = Role(role)
				}

				authUser := AuthUser{ID: userID, Roles: roles}
				ctx := context.WithValue(r.Context(), ctxKey{}, authUser)
				next.ServeHTTP(w, r.WithContext(ctx))
			},
		)
	}
}

func RequireRole(requiredRole Role) func(http.Handler) http.Handler {

	return func(next http.Handler) http.Handler {

		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				authUser, ok := AuthUserFrom(r.Context())

				if !ok {
					httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
					return
				}

				for _, role := range authUser.Roles {

					if role == requiredRole {
						next.ServeHTTP(w, r)
						return
					}
				}

				httpx.WriteError(w, http.StatusForbidden, "forbidden")
			},
		)
	}
}
