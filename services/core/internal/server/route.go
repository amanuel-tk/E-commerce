package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/amanuel-tk/E-commerce/services/core/internal/catalog"
	"github.com/amanuel-tk/E-commerce/services/core/internal/httpx"
	"github.com/amanuel-tk/E-commerce/services/core/internal/order"
	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
	"github.com/amanuel-tk/E-commerce/services/core/internal/stock"
	"github.com/amanuel-tk/E-commerce/services/core/internal/user"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type Deps struct {
	Logger      *slog.Logger
	DB          *pgxpool.Pool
	RDB         *redis.Client
	UserHandler *user.Handler
	Catalog     *catalog.Handler
	UserAuth    func(http.Handler) http.Handler
	Stock       *stock.Handler
	Payment     *payment.Handler
	Order       *order.Handler
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(

		otelhttp.NewMiddleware("http.server"),
		traceRoute,
		middleware.RequestID,
		middleware.RealIP,
		requestLogger(d.Logger),
		middleware.Recoverer,
		middleware.Timeout(30*time.Second),
	)

	r.Get("/healthz", healthHandler(d))

	r.Route("/api/v1", func(r chi.Router) {
		d.UserHandler.RegisterRoutes(r, d.UserAuth)
		d.Catalog.RegisterRoutes(r, d.UserAuth, user.RequireRole(user.RoleAdmin))
		d.Stock.RegisterRoutes(r, d.UserAuth)
		d.Order.RegisterRoutes(r, d.UserAuth)
	})
	if d.Payment != nil {
		r.Route("/dev/payments", func(r chi.Router) {
			d.Payment.RegisterRoutes(r)
		})
	}

	return r
}

func traceRoute(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			routeCtx := chi.RouteContext(r.Context())
			if routeCtx == nil {
				return
			}

			pattern := routeCtx.RoutePattern()
			if pattern == "" {
				return
			}

			span := trace.SpanFromContext(r.Context())

			span.SetName(r.Method + " " + pattern)

			span.SetAttributes(
				attribute.String("http.route", pattern),
			)
		}()

		next.ServeHTTP(w, r)
	})
}

func requestLogger(l *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}

			l.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration", time.Since(start),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

func healthHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		status := map[string]string{"postgres": "ok", "redis": "ok"}
		code := http.StatusOK

		if err := d.DB.Ping(ctx); err != nil {
			status["postgres"], code = "down", http.StatusServiceUnavailable
		}

		if err := d.RDB.Ping(ctx).Err(); err != nil {
			status["redis"], code = "down", http.StatusServiceUnavailable
		}

		httpx.WriteJSON(w, code, status)
	}
}
