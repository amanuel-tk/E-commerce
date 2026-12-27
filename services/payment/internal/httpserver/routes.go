package httpserver

import "net/http"

func NewRouter(h *Handler) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /webhooks/chapa", h.ChapaWebhook)

	return mux
}
