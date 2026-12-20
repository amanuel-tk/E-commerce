package inventoryclient

import (
	"fmt"

	"github.com/amanuel-tk/E-commerce/services/core/internal/order"
	"github.com/amanuel-tk/E-commerce/services/core/internal/stock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mapStockError(err error) error {
	if err == nil {
		return nil
	}

	st := status.Convert(err)

	switch st.Code() {
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %s", stock.ErrInvalid, st.Message())

	case codes.NotFound:
		return stock.ErrNotFound

	case codes.FailedPrecondition:
		return stock.ErrStockTooLow
	case codes.Unavailable:
		return fmt.Errorf("%w: %w", stock.ErrUnavailable, err)

	case codes.DeadlineExceeded:
		return fmt.Errorf("%w: %w", stock.ErrTimeout, err)

	default:
		return err
	}
}

func mapOrderError(err error) error {
	if err == nil {
		return nil
	}

	st := status.Convert(err)

	switch st.Code() {
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %s", order.ErrInvalidRequest, st.Message())

	case codes.ResourceExhausted:
		return fmt.Errorf("%w: %s", order.ErrOutOfStock, st.Message())

	case codes.FailedPrecondition:
		return fmt.Errorf("%w: %w", order.ErrReservationClosed, err)

	case codes.Unavailable:
		return fmt.Errorf("%w: %w", order.ErrInventoryUnavailable, err)

	case codes.DeadlineExceeded:
		return fmt.Errorf("%w: %w", order.ErrInventoryTimeout, err)

	default:
		return err
	}
}
