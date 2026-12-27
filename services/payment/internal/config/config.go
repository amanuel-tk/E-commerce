package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	GRPCAddr           string
	HTTPAddr           string
	DatabaseURL        string
	LogLevel           string
	LogFormat          string
	Env                string
	PublicBaseURL      string
	ChapaSecretKey     string
	ChapaBaseURL       string
	ChapaWebhookSecret string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		GRPCAddr: getEnv(
			"PAYMENT_GRPC_ADDR",
			"127.0.0.1:9091",
		),
		HTTPAddr: getEnv(
			"PAYMENT_HTTP_ADDR",
			"127.0.0.1:8081",
		),
		DatabaseURL: os.Getenv("PAYMENT_DATABASE_URL"),
		LogLevel:    getEnv("PAYMENT_LOG_LEVEL", "info"),
		LogFormat:   getEnv("PAYMENT_LOG_FORMAT", "text"),
		Env:         getEnv("PAYMENT_ENV", "production"),
		PublicBaseURL: getEnv(
			"PUBLIC_BASE_URL",
			"http://localhost:3000",
		),
		ChapaSecretKey: strings.TrimSpace(
			os.Getenv("CHAPA_TEST_PRIV"),
		),
		ChapaBaseURL: getEnv(
			"CHAPA_BASE_URL",
			"https://api.chapa.global",
		),
		ChapaWebhookSecret: strings.TrimSpace(
			os.Getenv("CHAPA_WEBHOOK_SECRET"),
		),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf(
			"PAYMENT_DATABASE_URL is required",
		)
	}

	if cfg.Env != "dev" {
		return nil, fmt.Errorf(
			"payment integration is currently development only",
		)
	}

	if cfg.ChapaSecretKey != "" &&
		cfg.ChapaWebhookSecret == "" {
		return nil, fmt.Errorf(
			"CHAPA_WEBHOOK_SECRET is required when Chapa is enabled",
		)
	}

	return cfg, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}
