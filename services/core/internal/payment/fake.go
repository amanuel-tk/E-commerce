package payment

import (
	"context"
	"strings"
)

type Fake struct {
	baseURL string // example: http://localhost:8080
}

func NewFake(baseURL string) *Fake {
	return &Fake{baseURL: strings.TrimRight(baseURL, "/")}
}

func (f *Fake) Name() string { return "fake" }

func (f *Fake) CreatePayment(_ context.Context, req CreateRequest) (ProviderPayment, error) {
	ref := "fake_" + req.OrderID.String()
	return ProviderPayment{
		Ref:         ref,
		CheckoutURL: f.baseURL + "/dev/payments/" + ref,
	}, nil
}

var _ Provider = (*Fake)(nil)
