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

	default:
		return err
	}
}
