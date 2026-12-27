package payment

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	Amount            int64             `json:"amount"`
	Currency          string            `json:"currency"`
	MerchantReference string            `json:"merchant_reference"`
	Meta              map[string]string `json:"meta"`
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
type chapaVerifyResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`

	Data struct {
		ChapaReference    string `json:"chapa_reference"`
		MerchantReference string `json:"merchant_reference"`
		Amount            int64  `json:"amount"`
		ServiceFee        int64  `json:"service_fee"`
		Currency          string `json:"currency"`
		Status            string `json:"status"`
	} `json:"data"`
}

var _ PaymentVerifier = (*Chapa)(nil)

var _ Provider = (*Chapa)(nil)

func chapaMerchantReference(orderID uuid.UUID) string {
	hash := sha256.Sum256(orderID[:])
	return fmt.Sprintf("%x", hash[:10])
}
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

	merchantRef := chapaMerchantReference(req.OrderID)

	payload := chapaCreateRequest{
		Amount:            req.AmountMinor,
		Currency:          currency,
		MerchantReference: merchantRef,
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
		Ref:         merchantRef,
		CheckoutURL: checkoutURL,
	}, nil
}

func (c *Chapa) VerifyPayment(ctx context.Context, providerRef string) (ProviderVerification, error) {

	providerRef = strings.TrimSpace(providerRef)

	if providerRef == "" || providerRef == "." || providerRef == ".." {
		return ProviderVerification{}, fmt.Errorf("invalid chapa payment reference")
	}

	endpoint := c.baseURL + "/v2/payments/" + url.PathEscape(providerRef) + "/verify"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)

	if err != nil {
		return ProviderVerification{}, fmt.Errorf("create chapa verification request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return ProviderVerification{}, fmt.Errorf("send chapa verification request: %w", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ProviderVerification{}, fmt.Errorf("chapa verification returned HTTP status %d", resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20

	body, err := io.ReadAll(
		io.LimitReader(resp.Body, maxResponseBytes+1),
	)

	if err != nil {
		return ProviderVerification{}, fmt.Errorf("read chapa verification response: %w", err)
	}

	if len(body) > maxResponseBytes {
		return ProviderVerification{}, fmt.Errorf("chapa verification response too large")
	}

	var result chapaVerifyResponse

	if err := json.Unmarshal(body, &result); err != nil {
		return ProviderVerification{}, fmt.Errorf("decode chapa verification response: %w", err)
	}

	if result.Status != "success" {
		return ProviderVerification{}, fmt.Errorf("chapa payment verification failed")
	}
	if strings.TrimSpace(result.Data.ChapaReference) == "" {
		return ProviderVerification{}, fmt.Errorf("missing chapa payment reference")
	}

	if result.Data.Amount <= 0 {
		return ProviderVerification{}, fmt.Errorf("invalid chapa payment amount")
	}

	if result.Data.Currency == "" || result.Data.Status == "" {
		return ProviderVerification{}, fmt.Errorf("incomplete chapa verification response")
	}

	return ProviderVerification{
		Ref:               result.Data.ChapaReference,
		MerchantReference: result.Data.MerchantReference,
		AmountMinor:       result.Data.Amount,
		ServiceFeeMinor:   result.Data.ServiceFee,
		Currency:          result.Data.Currency,
		Status:            result.Data.Status,
	}, nil
}
