package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Chapa struct {
	secretKey string
	baseURL   string
	client    *http.Client
}

type chapaCreateRequest struct {
	Amount   int64             `json:"amount"`
	Currency string            `json:"currency"`
	Meta     map[string]string `json:"meta"`
}

type chapaCreateResponse struct {
	Message string `json:"message"`
	Status  string `json:"status"`

	Data struct {
		CheckoutURL string `json:"checkout_url"`
	} `json:"data"`

	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

var _ Provider = (*Chapa)(nil)

func NewChapa(secretKey string, baseURL string) (*Chapa, error) {
	secretKey = strings.TrimSpace(secretKey)
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")

	if secretKey == "" {
		return nil, fmt.Errorf("chapa secret key is required")
	}

	if !strings.HasPrefix(secretKey, "CHAPA_TEST_") {
		return nil, fmt.Errorf("chapa test key is required")
	}

	if baseURL != "https://api.chapa.global" {
		return nil, fmt.Errorf("invalid chapa base url")
	}

	return &Chapa{
		secretKey: secretKey,
		baseURL:   baseURL,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Chapa) Name() string {
	return "chapa"
}

func (c *Chapa) CreatePayment(ctx context.Context, req CreateRequest) (ProviderPayment, error) {

	if req.OrderID == uuid.Nil {
		return ProviderPayment{}, fmt.Errorf("order_id is required")
	}

	if req.AmountMinor < 100 {
		return ProviderPayment{}, ErrInvalidAmount
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))

	if currency != "ETB" {
		return ProviderPayment{}, ErrInvalidCurrency
	}

	payload := chapaCreateRequest{
		Amount:   req.AmountMinor,
		Currency: currency,
		Meta: map[string]string{
			"order_id": req.OrderID.String(),
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return ProviderPayment{}, fmt.Errorf("encode chapa request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/v2/payments/hosted",
		bytes.NewReader(body),
	)
	if err != nil {
		return ProviderPayment{}, fmt.Errorf("create chapa request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+c.secretKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.OrderID.String())

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return ProviderPayment{}, fmt.Errorf("send chapa request: %w", err)
	}
	defer resp.Body.Close()

	var result chapaCreateResponse

	decodeErr := json.NewDecoder(
		io.LimitReader(resp.Body, 1<<20),
	).Decode(&result)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ProviderPayment{}, fmt.Errorf("chapa returned HTTP status %d, code: %s", resp.StatusCode, result.Error.Code)
	}

	if decodeErr != nil {
		return ProviderPayment{}, fmt.Errorf("decode chapa response: %w", decodeErr)
	}

	if result.Status != "success" {
		return ProviderPayment{}, fmt.Errorf("chapa payment initialization failed")
	}

	checkoutURL := strings.TrimSpace(result.Data.CheckoutURL)

	parsedURL, err := url.Parse(checkoutURL)
	if err != nil ||
		parsedURL.Scheme != "https" ||
		parsedURL.Hostname() != "checkout.chapa.global" ||
		parsedURL.User != nil {

		return ProviderPayment{}, fmt.Errorf("invalid chapa checkout url")
	}

	providerRef := path.Base(parsedURL.Path)

	if providerRef == "." || providerRef == "/" || providerRef == "" {
		return ProviderPayment{}, fmt.Errorf("missing chapa payment reference")
	}

	return ProviderPayment{
		Ref:         providerRef,
		CheckoutURL: checkoutURL,
	}, nil
}
