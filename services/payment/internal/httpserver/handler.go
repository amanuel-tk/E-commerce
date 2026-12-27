package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

type ChapaWebhookProcessor interface {
	ProcessChapaWebhook(ctx context.Context, merchantRef string, chapaRef string) error
}

type Handler struct {
	svc         ChapaWebhookProcessor
	log         *slog.Logger
	chapaSecret string
}

type chapaWebhookRequest struct {
	WebhookType string `json:"webhook_type"`
	Event       string `json:"event"`
	Status      string `json:"status"`
	Mode        string `json:"mode"`
	ChapaRef    string `json:"chapa_reference"`
	MerchantRef string `json:"merchant_reference"`
}

func NewHandler(svc ChapaWebhookProcessor, log *slog.Logger, chapaSecret string) (*Handler, error) {

	if strings.TrimSpace(chapaSecret) == "" {
		return nil, fmt.Errorf("chapa webhook secret is required")
	}

	if svc == nil || log == nil {
		return nil, fmt.Errorf("webhook service and logger are required")
	}

	return &Handler{
		svc:         svc,
		log:         log,
		chapaSecret: chapaSecret,
	}, nil
}

func (h *Handler) ChapaWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	reject := func(code int, reason string) {
		h.log.WarnContext(ctx, "chapa webhook rejected", "http_status", code, "reason", reason)

		http.Error(w, reason, code)
	}

	h.log.InfoContext(ctx, "chapa webhook received", "method", r.Method, "path", r.URL.Path, "has_signature", r.Header.Get("X-Chapa-Signature") != "")

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			reject(http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		reject(http.StatusBadRequest, "invalid request body")
		return
	}

	signature := r.Header.Get("X-Chapa-Signature")

	if !verifyChapaSignature(body, signature, h.chapaSecret) {
		reject(http.StatusUnauthorized, "invalid webhook signature")
		return
	}

	h.log.InfoContext(ctx, "chapa signature verified")

	var event chapaWebhookRequest

	if err := json.Unmarshal(body, &event); err != nil {
		reject(http.StatusBadRequest, "invalid webhook payload")
		return
	}

	h.log.InfoContext(
		ctx,
		"chapa webhook authenticated",
		"webhook_type", event.WebhookType,
		"event", event.Event,
		"status", event.Status,
		"mode", event.Mode,
		"chapa_ref", event.ChapaRef,
		"merchant_ref", event.MerchantRef,
	)

	if event.Mode != "test" {
		reject(http.StatusForbidden, "invalid payment environment")
		return
	}

	if event.WebhookType != "payment" || event.Event != "payment.success" || event.Status != "success" {

		h.log.InfoContext(ctx, "chapa webhook ignored")
		w.WriteHeader(http.StatusOK)
		return
	}

	chapaRef := strings.TrimSpace(event.ChapaRef)
	merchantRef := strings.TrimSpace(event.MerchantRef)

	if chapaRef == "" {
		reject(http.StatusBadRequest, "missing chapa reference")
		return
	}

	if err := h.svc.ProcessChapaWebhook(ctx, merchantRef, chapaRef); err != nil {

		h.log.ErrorContext(ctx, "chapa webhook processing failed", "merchant_ref", merchantRef, "chapa_ref", chapaRef, "err", err)

		reject(http.StatusServiceUnavailable, "payment processing failed")
		return
	}

	h.log.InfoContext(ctx, "chapa webhook processed successfully", "merchant_ref", merchantRef, "chapa_ref", chapaRef)

	w.WriteHeader(http.StatusOK)
}
