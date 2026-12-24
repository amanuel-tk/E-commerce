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
	"github.com/amanuel-tk/E-commerce/pkg/postgres"
	paymentv1 "github.com/amanuel-tk/E-commerce/proto/payment/v1"
	"github.com/amanuel-tk/E-commerce/services/payment/internal/config"
	"github.com/amanuel-tk/E-commerce/services/payment/internal/grpcserver"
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

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	db, err := postgres.NewDatabase(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}

	defer db.Close()

	paymentRepo := payment.NewRepository(db)
	paymentProvider := payment.NewFake(cfg.PublicBaseURL)
	paymentSvc := payment.NewService(paymentRepo, paymentProvider)

	paymentHandler := grpcserver.NewServer(paymentSvc, lg)

	grpcSrv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			grpcx.UnaryLogging(lg),
			grpcx.UnaryRecovery(lg),
		),
	)

	paymentv1.RegisterPaymentServiceServer(grpcSrv, paymentHandler)

	if cfg.Env == "dev" {
		reflection.Register(grpcSrv)
	}

	listener, err := net.Listen("tcp", cfg.GRPCAddr)

	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}

	defer listener.Close()
	serverErr := make(chan error, 1)

	go func() {
		lg.Info("payment grpc server started", "addr", listener.Addr().String())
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
		lg.Info("shutting down payment grpc server")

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

	lg.Info("payment  service stopped")

	return runErr

}
