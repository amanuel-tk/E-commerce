package grpcserver

import (
	"context"
	"errors"
	"log/slog"

	inventoryv1 "github.com/amanuel-tk/E-commerce/proto/inventory/v1"
	"github.com/amanuel-tk/E-commerce/services/inventory/internal/inventory"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Server struct {
	inventoryv1.UnimplementedInventoryServiceServer
	svc *inventory.Service
	log *slog.Logger
}

var _ inventoryv1.InventoryServiceServer = (*Server)(nil)

func NewServer(svc *inventory.Service, log *slog.Logger) *Server {
	return &Server{
		svc: svc,
		log: log,
	}
}

func (s *Server) SetStock(ctx context.Context, req *inventoryv1.SetStockRequest) (*inventoryv1.SetStockResponse, error) {
	pid, err := parseUUID("product_id", req.GetProductId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	if req.OnHand == nil {
		return nil, status.Error(codes.InvalidArgument, "on_hand is required")
	}

	stock, err := s.svc.SetStock(ctx, pid, int(req.GetOnHand()))

	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.SetStockResponse{Stock: toProtoStock(stock)}, nil

}

func (s *Server) GetStock(ctx context.Context, req *inventoryv1.GetStockRequest) (*inventoryv1.GetStockResponse, error) {
	pid, err := parseUUID("product_id", req.GetProductId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	stock, err := s.svc.GetStock(ctx, pid)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.GetStockResponse{Stock: toProtoStock(stock)}, nil
}

func toProtoStock(stock inventory.Stock) *inventoryv1.Stock {
	return &inventoryv1.Stock{
		ProductId: stock.ProductID.String(),
		OnHand:    int32(stock.OnHand),
		Reserved:  int32(stock.Reserved),
		Available: int32(stock.Available()),
		UpdatedAt: timestamppb.New(stock.UpdatedAt),
	}
}

func parseUUID(field, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, &inventory.ValidationError{Field: field, Message: "must be a valid nonzero UUID"}
	}
	return id, nil
}

func (s *Server) toGRPCError(ctx context.Context, err error) error {
	var validationErr *inventory.ValidationError

	switch {
	case err == nil:
		return nil

	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")

	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")

	case errors.As(err, &validationErr):
		return status.Error(codes.InvalidArgument, validationErr.Error())

	case errors.Is(err, inventory.ErrNotFound):
		return status.Error(codes.NotFound, "not found")

	case errors.Is(err, inventory.ErrStockTooLow):
		return status.Error(codes.FailedPrecondition, err.Error())

	default:
		s.log.ErrorContext(ctx, "inventory grpc request failed", "err", err)
		return status.Error(codes.Internal, "internal server error")
	}
}
