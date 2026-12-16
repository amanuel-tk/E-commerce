package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/amanuel-tk/E-commerce/pkg/grpcx"
	"github.com/amanuel-tk/E-commerce/pkg/logger"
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

	lg.Info("inventory grpc server started", "addr", listener.Addr().String())

	return grpcSrv.Serve(listener)

}
