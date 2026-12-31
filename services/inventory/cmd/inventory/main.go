package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/amanuel-tk/E-commerce/pkg/grpcx"
	"github.com/amanuel-tk/E-commerce/pkg/logger"
	"github.com/amanuel-tk/E-commerce/pkg/otelx"
	"github.com/amanuel-tk/E-commerce/pkg/postgres"
	inventoryv1 "github.com/amanuel-tk/E-commerce/proto/inventory/v1"
	"github.com/amanuel-tk/E-commerce/services/inventory/internal/config"
	"github.com/amanuel-tk/E-commerce/services/inventory/internal/grpcserver"
	"github.com/amanuel-tk/E-commerce/services/inventory/internal/inventory"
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

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	shutdownTracing, err := otelx.Setup(ctx, "inventory")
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

	lg.Info("OpenTelemetry initialized", "service", "inventory")

	db, err := postgres.NewDatabase(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}

	defer db.Close()

	inventoryRepo := inventory.NewRepository(db)
	inventorySvc := inventory.NewService(inventoryRepo)

	inventoryHandler := grpcserver.NewServer(inventorySvc, lg)

	grpcSrv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			grpcx.UnaryLogging(lg),
			grpcx.UnaryRecovery(lg),
		),
	)

	inventoryv1.RegisterInventoryServiceServer(grpcSrv, inventoryHandler)

	if cfg.Env == "dev" {
		reflection.Register(grpcSrv)
	}

	listener, err := net.Listen("tcp", cfg.GRPCAddr)

	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}

	defer listener.Close()

	expiry := inventory.NewExpiryWorker(inventoryRepo, lg, cfg.ExpiryInterval, cfg.ExpiryBatch)

	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		expiry.Run(ctx)
	}()

	defer func() {
		stop()
		<-workerDone
	}()

	serverErr := make(chan error, 1)

	go func() {
		lg.Info("inventory grpc server started", "addr", listener.Addr().String())
		serverErr <- grpcSrv.Serve(listener)
	}()

	var runErr error

	select {
	case err := <-serverErr:
		if err != nil {
			runErr = fmt.Errorf("grpc server: %w", err)
			lg.Error("grpc server failed", "err", err)

		}

	case <-ctx.Done():
		lg.Info("shutting down inventory grpc server")

	}
	stop()
	shutdownDone := make(chan struct{})

	go func() {
		grpcSrv.GracefulStop()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
		lg.Info("grpc server stopped gracefully")

	case <-time.After(10 * time.Second):
		lg.Warn("graceful shutdown timeout, forcing shutdown")
		grpcSrv.Stop()
	}

	<-workerDone

	lg.Info("inventory service stopped")

	return runErr

}
