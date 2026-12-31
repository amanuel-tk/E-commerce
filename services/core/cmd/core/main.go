package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/amanuel-tk/E-commerce/pkg/logger"
	"github.com/amanuel-tk/E-commerce/pkg/otelx"
	"github.com/amanuel-tk/E-commerce/pkg/postgres"
	"github.com/amanuel-tk/E-commerce/services/core/internal/catalog"
	"github.com/amanuel-tk/E-commerce/services/core/internal/config"
	"github.com/amanuel-tk/E-commerce/services/core/internal/database"
	"github.com/amanuel-tk/E-commerce/services/core/internal/inventoryclient"
	"github.com/amanuel-tk/E-commerce/services/core/internal/paymentclient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/amanuel-tk/E-commerce/services/core/internal/order"
	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
	"github.com/amanuel-tk/E-commerce/services/core/internal/server"
	"github.com/amanuel-tk/E-commerce/services/core/internal/stock"
	"github.com/amanuel-tk/E-commerce/services/core/internal/user"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}

	lg, err := logger.New(cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := otelx.Setup(ctx, "core")

	defer func() {
		traceCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancel()

		if err := shutdownTracing(traceCtx); err != nil {
			lg.Error("OpenTelemetry shutdown failed", "err", err)
		}
	}()

	lg.Info("OpenTelemetry initialized", "service", "core")

	if err != nil {
		return fmt.Errorf("initialize OpenTelemetry: %w", err)
	}

	db, err := postgres.NewDatabase(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	rdb, err := database.NewRedis(ctx, cfg.RedisAddr)
	if err != nil {
		return err
	}
	defer rdb.Close()

	privKey, err := os.ReadFile(cfg.JWTPrivateKeyPath)
	if err != nil {
		return err
	}

	tm, err := user.NewTokenManager(privKey, user.TokenConfig{
		Issuer:    "user-service",
		Audience:  "shop",
		KeyID:     "2026-10",
		AccessTTL: 15 * time.Minute,
	})

	if err != nil {
		return err
	}

	userRepo := user.NewRepository(db)

	userSVC, err := user.NewService(
		userRepo,
		userRepo,
		user.NewBcryptHasher(12),
		tm,
		user.ServiceConfig{
			RefreshTTL: 30 * 24 * time.Hour,
		},
		lg,
	)
	if err != nil {
		return err
	}

	cookieSecure := os.Getenv("COOKIE_SECURE") != "false"

	userHandler := user.NewHandler(
		userSVC,
		user.CookieConfig{
			Name:   "refresh_token",
			Path:   "/api/v1/auth",
			Secure: cookieSecure,
		},
		lg,
	)

	catalogRepo := catalog.NewRepository(db)
	catalogSvc := catalog.NewService(catalogRepo)
	catalogHandler := catalog.NewHandler(catalogSvc, lg)

	inventoryConn, err := grpc.NewClient(cfg.InventoryGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))

	if err != nil {
		return fmt.Errorf("error initializing inventory grpc client: %w", err)
	}

	defer inventoryConn.Close()

	inventoryClient := inventoryclient.NewClient(inventoryConn, cfg.InventoryRPCTimeout)

	lg.Info("inventory grpc client initialized", "addr", cfg.InventoryGRPCAddr, "timeout", cfg.InventoryRPCTimeout)

	stockSvc := stock.NewService(catalogSvc, inventoryClient)
	stockHandler := stock.NewHandler(stockSvc, lg)

	paymentConn, err := grpc.NewClient(cfg.PaymentGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("error initializing payment grpc client: %w", err)
	}

	defer paymentConn.Close()

	paymentClient := paymentclient.NewClient(paymentConn, cfg.PaymentRPCTimeout)

	lg.Info("payment grpc client initialized", "addr", cfg.PaymentGRPCAddr, "timeout", cfg.PaymentRPCTimeout)

	orderRepo := order.NewRepository(db)
	orderSvc := order.NewService(
		orderRepo,
		catalogSvc,
		inventoryClient,
		paymentClient,
		order.Config{ReserveTTL: 15 * time.Minute},
		lg,
	)
	orderHandler := order.NewHandler(orderSvc, lg)

	workerCtx, cancelWorker := context.WithCancel(ctx)

	workerDone := make(chan struct{})

	go func() {
		defer close(workerDone)

		orderSvc.RunPaymentReconciliation(
			workerCtx,
			10*time.Second,
			100,
		)
	}()

	defer func() {
		cancelWorker()
		<-workerDone
	}()

	var paymentHandler *payment.Handler

	if cfg.Env == "dev" {
		paymentHandler = payment.NewHandler(
			paymentClient,
			lg,
			orderSvc.HandlePaymentResult,
		)
	}

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: server.NewRouter(server.Deps{
			Logger:      lg,
			DB:          db,
			RDB:         rdb,
			UserHandler: userHandler,
			UserAuth:    user.Authenticate(tm),
			Catalog:     catalogHandler,
			Stock:       stockHandler,
			Payment:     paymentHandler,
			Order:       orderHandler,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		lg.Info("server starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("server failed: %w", err)
	case <-ctx.Done():
		lg.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	lg.Info("server stopped")
	return nil
}
