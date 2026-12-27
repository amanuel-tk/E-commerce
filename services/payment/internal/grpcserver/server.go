package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	paymentv1 "github.com/amanuel-tk/E-commerce/proto/payment/v1"
	"github.com/amanuel-tk/E-commerce/services/payment/internal/payment"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Server struct {
	paymentv1.UnimplementedPaymentServiceServer
	svc *payment.Service
	log *slog.Logger
}

var _ paymentv1.PaymentServiceServer = (*Server)(nil)

func NewServer(svc *payment.Service, log *slog.Logger) *Server {
	return &Server{
		svc: svc,
		log: log,
	}
}

func (s *Server) CreatePayment(ctx context.Context, req *paymentv1.CreatePaymentRequest) (*paymentv1.CreatePaymentResponse, error) {
	orderID, err := parseUUID("order_id", req.GetOrderId())
	if err != nil {
		return nil, err
	}

	p, err := s.svc.CreatePayment(ctx, orderID, req.GetAmountMinor(), req.GetCurrency(), req.GetProvider())
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &paymentv1.CreatePaymentResponse{
		Payment: toProtoPayment(p),
	}, nil
}

func (s *Server) GetPaymentByOrderId(ctx context.Context, req *paymentv1.GetPaymentByOrderIdRequest) (*paymentv1.GetPaymentByOrderIdResponse, error) {

	orderID, err := parseUUID("order_id", req.GetOrderId())

	if err != nil {
		return nil, err
	}

	p, err := s.svc.GetByOrderID(ctx, orderID)

	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &paymentv1.GetPaymentByOrderIdResponse{
		Payment: toProtoPayment(p),
	}, nil

}

func (s *Server) GetPaymentByProviderRef(ctx context.Context, req *paymentv1.GetPaymentByProviderRefRequest) (*paymentv1.GetPaymentByProviderRefResponse, error) {
	providerRef := strings.TrimSpace(req.GetProviderRef())

	if providerRef == "" {
		return nil, status.Error(codes.InvalidArgument, "provider_ref is required")
	}
	p, err := s.svc.GetByProviderRef(ctx, providerRef)

	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &paymentv1.GetPaymentByProviderRefResponse{
		Payment: toProtoPayment(p),
	}, nil
}

func (s *Server) MarkSucceeded(ctx context.Context, req *paymentv1.MarkSucceededRequest) (*paymentv1.MarkSucceededResponse, error) {
	paymentID, err := parseUUID("payment_id", req.GetPaymentId())

	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "payment_id is required")
	}

	p, err := s.svc.GetByID(ctx, paymentID)

	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	changed, err := s.svc.MarkSucceeded(ctx, paymentID)

	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &paymentv1.MarkSucceededResponse{
		Changed: changed,
		OrderId: p.OrderID.String(),
	}, nil

}

func (s *Server) MarkFailed(ctx context.Context, req *paymentv1.MarkFailedRequest) (*paymentv1.MarkFailedResponse, error) {
	paymentID, err := parseUUID("payment_id", req.GetPaymentId())
	if err != nil {
		return nil, err
	}

	p, err := s.svc.GetByID(ctx, paymentID)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	changed, err := s.svc.MarkFailed(ctx, paymentID)
	if err != nil {
		return nil, s.toGRPCError(ctx, err)
	}

	return &paymentv1.MarkFailedResponse{
		Changed: changed,
		OrderId: p.OrderID.String(),
	}, nil
}

func parseUUID(field, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, status.Errorf(codes.InvalidArgument, "%s must be a valid nonzero UUID", field)
	}

	return id, nil
}

func toProtoPayment(p payment.Payment) *paymentv1.Payment {
	return &paymentv1.Payment{
		Id:          p.ID.String(),
		OrderId:     p.OrderID.String(),
		Provider:    p.Provider,
		ProviderRef: p.ProviderRef,
		CheckoutUrl: p.CheckoutURL,
		AmountMinor: p.AmountMinor,
		Currency:    p.Currency,
		Status:      string(p.Status),
		CreatedAt:   timestamppb.New(p.CreatedAt),
		UpdatedAt:   timestamppb.New(p.UpdatedAt),
	}
}

func (s *Server) toGRPCError(ctx context.Context, err error) error {
	switch {
	case err == nil:
		return nil

	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")

	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")

	case errors.Is(err, payment.ErrInvalidAmount),
		errors.Is(err, payment.ErrInvalidCurrency),
		errors.Is(err, payment.ErrInvalidProvider):
		return status.Error(codes.InvalidArgument, err.Error())

	case errors.Is(err, payment.ErrNotFound):
		return status.Error(codes.NotFound, "payment not found")

	case errors.Is(err, payment.ErrPaymentConflict):
		return status.Error(codes.AlreadyExists, err.Error())

	case errors.Is(err, payment.ErrProvider):
		s.log.ErrorContext(ctx, "payment provider failed", "err", err)
		return status.Error(codes.Unavailable, "payment provider unavailable")
	case errors.Is(err, payment.ErrManualTransitionForbidden):
		return status.Error(codes.PermissionDenied, err.Error())

	default:
		s.log.ErrorContext(ctx, "payment grpc request failed", "err", err)
		return status.Error(codes.Internal, "internal server error")
	}
}
