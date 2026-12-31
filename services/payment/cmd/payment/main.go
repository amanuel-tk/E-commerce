package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/amanuel-tk/E-commerce/pkg/grpcx"
	"github.com/amanuel-tk/E-commerce/pkg/logger"
	"github.com/amanuel-tk/E-commerce/pkg/otelx"
	"github.com/amanuel-tk/E-commerce/pkg/postgres"

	paymentv1 "github.com/amanuel-tk/E-commerce/proto/payment/v1"

	"github.com/amanuel-tk/E-commerce/services/payment/internal/config"
	"github.com/amanuel-tk/E-commerce/services/payment/internal/grpcserver"
	"github.com/amanuel-tk/E-commerce/services/payment/internal/httpserver"
	"github.com/amanuel-tk/E-commerce/services/payment/internal/payment"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	lg, err := logger.New(cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	defer stop()

	shutdownTracing, err := otelx.Setup(ctx, "payment")
	if err != nil {
		return fmt.Errorf("initialize OpenTelemetry: %w", err)
	}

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

	lg.Info("OpenTelemetry initialized", "service", "payment")

	db, err := postgres.NewDatabase(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}

	defer db.Close()

	paymentRepo := payment.NewRepository(db)

	providers := make([]payment.Provider, 0, 2)

	if cfg.Env == "dev" {
		providers = append(providers, payment.NewFake(cfg.PublicBaseURL))
	}

	if cfg.ChapaSecretKey != "" {
		chapaProvider, err := payment.NewChapa(cfg.ChapaSecretKey, cfg.ChapaBaseURL)

		if err != nil {
			return fmt.Errorf("initialize chapa provider: %w", err)
		}

		providers = append(providers, chapaProvider)
	}

	if len(providers) == 0 {
		return fmt.Errorf("no payment providers configured")
	}

	for _, provider := range providers {
		lg.Info("payment provider registered", "provider", provider.Name())
	}

	paymentSvc := payment.NewService(paymentRepo, providers...)

	grpcHandler := grpcserver.NewServer(paymentSvc, lg)

	grpcSrv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(grpcx.UnaryLogging(lg), grpcx.UnaryRecovery(lg)))

	paymentv1.RegisterPaymentServiceServer(grpcSrv, grpcHandler)

	if cfg.Env == "dev" {
		reflection.Register(grpcSrv)
	}

	grpcListener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}

	defer grpcListener.Close()

	var httpSrv *http.Server
	var httpListener net.Listener

	if cfg.ChapaSecretKey != "" {
		webhookHandler, err := httpserver.NewHandler(paymentSvc, lg, cfg.ChapaWebhookSecret)

		if err != nil {
			return fmt.Errorf("initialize webhook handler: %w", err)
		}

		httpSrv = &http.Server{
			Addr:              cfg.HTTPAddr,
			Handler:           httpserver.NewRouter(webhookHandler),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      20 * time.Second,
			IdleTimeout:       60 * time.Second,
		}

		httpListener, err = net.Listen("tcp", cfg.HTTPAddr)

		if err != nil {
			return fmt.Errorf("listen webhook http: %w", err)
		}

		defer httpListener.Close()
	}

	serverErr := make(chan error, 2)
	go func() {
		lg.Info("payment grpc server started", "addr", grpcListener.Addr().String())

		serverErr <- grpcSrv.Serve(grpcListener)
	}()

	if httpSrv != nil {
		go func() {
			lg.Info("payment webhook server started", "addr", httpListener.Addr().String())

			err := httpSrv.Serve(httpListener)

			if errors.Is(err, http.ErrServerClosed) {
				err = nil
			}

			serverErr <- err
		}()
	}

	var runErr error

	select {
	case err := <-serverErr:
		if err != nil {
			runErr = fmt.Errorf("payment server: %w", err)
			lg.Error("payment server failed", "err", err)
		}

	case <-ctx.Done():
		lg.Info("payment shutdown signal received")
	}

	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	grpcDone := make(chan struct{})

	go func() {
		defer close(grpcDone)
		grpcSrv.GracefulStop()
	}()

	if httpSrv != nil {
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			lg.Warn("http graceful shutdown failed", "err", err)

			runErr = errors.Join(runErr, fmt.Errorf("shutdown webhook http: %w", err))

			if closeErr := httpSrv.Close(); closeErr != nil {
				runErr = errors.Join(runErr, closeErr)
			}
		} else {
			lg.Info("payment webhook server stopped gracefully")
		}
	}

	select {
	case <-grpcDone:
		lg.Info("payment grpc server stopped gracefully")

	case <-shutdownCtx.Done():
		lg.Warn("grpc shutdown timeout, forcing shutdown")
		grpcSrv.Stop()
	}

	lg.Info("payment service stopped")

	return runErr
}
