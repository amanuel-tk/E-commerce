package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"time"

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
	productID, err := parseUUID("product_id", req.GetProductId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	if req.OnHand == nil {
		return nil, status.Error(codes.InvalidArgument, "on_hand is required")
	}

	stock, err := s.svc.SetStock(ctx, productID, int(req.GetOnHand()))

	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.SetStockResponse{Stock: toProtoStock(stock)}, nil

}

func (s *Server) GetStock(ctx context.Context, req *inventoryv1.GetStockRequest) (*inventoryv1.GetStockResponse, error) {
	productID, err := parseUUID("product_id", req.GetProductId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	stock, err := s.svc.GetStock(ctx, productID)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.GetStockResponse{Stock: toProtoStock(stock)}, nil
}

func (s *Server) Reserve(ctx context.Context, req *inventoryv1.ReserveRequest) (*inventoryv1.ReserveResponse, error) {
	orderID, err := parseUUID("order_id", req.GetOrderId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	items := make([]inventory.Item, len(req.GetItems()))
	for i, item := range req.GetItems() {
		productID, err := parseUUID("product_id", item.GetProductId())
		if err != nil {
			return nil, s.toGRPCError(ctx, err)
		}
		items[i] = inventory.Item{
			ProductID: productID,
			Quantity:  int(item.GetQuantity()),
		}
	}

	var ttl time.Duration

	if d := req.GetTtl(); d != nil {
		if err := d.CheckValid(); err != nil {
			return nil, status.Error(
				codes.InvalidArgument,
				"invalid ttl",
			)
		}

		ttl = d.AsDuration()
	}

	reservation, err := s.svc.Reserve(ctx, orderID, items, ttl)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.ReserveResponse{
		Reservation: toProtoReservation(reservation),
	}, nil
}

func (s *Server) Commit(ctx context.Context, req *inventoryv1.CommitRequest) (*inventoryv1.CommitResponse, error) {
	orderID, err := parseUUID("order_id", req.GetOrderId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	err = s.svc.Commit(ctx, orderID)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.CommitResponse{}, nil
}

func (s *Server) Release(ctx context.Context, req *inventoryv1.ReleaseRequest) (*inventoryv1.ReleaseResponse, error) {
	orderID, err := parseUUID("order_id", req.GetOrderId())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	err = s.svc.Release(ctx, orderID)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &inventoryv1.ReleaseResponse{}, nil
}

func toProtoReservation(r inventory.Reservation) *inventoryv1.Reservation {
	return &inventoryv1.Reservation{
		Id:        r.ID.String(),
		OrderId:   r.OrderID.String(),
		Status:    string(r.Status),
		CreatedAt: timestamppb.New(r.CreatedAt),
		ExpiresAt: timestamppb.New(r.ExpiresAt),
		Items:     toProtoItems(r.Items),
	}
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

func toProtoItems(items []inventory.Item) []*inventoryv1.Item {
	result := make([]*inventoryv1.Item, len(items))

	for i, item := range items {
		result[i] = &inventoryv1.Item{
			ProductId: item.ProductID.String(),
			Quantity:  int32(item.Quantity),
		}
	}

	return result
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
	case errors.Is(err, inventory.ErrInsufficientStock):
		return status.Error(codes.ResourceExhausted, err.Error())

	case errors.Is(err, inventory.ErrReservationNotFound):
		return status.Error(codes.NotFound, err.Error())

	case errors.Is(err, inventory.ErrReservationClosed):
		return status.Error(codes.FailedPrecondition, err.Error())

	case errors.Is(err, inventory.ErrReservationConflict):
		return status.Error(codes.AlreadyExists, err.Error())

	default:
		s.log.ErrorContext(ctx, "inventory grpc request failed", "err", err)
		return status.Error(codes.Internal, "internal server error")
	}
}
