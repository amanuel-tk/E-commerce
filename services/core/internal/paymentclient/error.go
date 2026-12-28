package paymentclient

import (
	"fmt"

	"github.com/amanuel-tk/E-commerce/services/core/internal/payment"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mapPaymentError(err error) error {
	if err == nil {
		return nil
	}

	switch status.Code(err) {

	case codes.InvalidArgument:
		return fmt.Errorf("%w: %w", payment.ErrInvalidRequest, err)

	case codes.NotFound:
		return payment.ErrNotFound

	case codes.AlreadyExists:
		return fmt.Errorf("%w: %w", payment.ErrPaymentConflict, err)

	case codes.PermissionDenied:
		return fmt.Errorf("%w: %w", payment.ErrManualTransitionForbidden, err)

	default:
		return err
	}
}
