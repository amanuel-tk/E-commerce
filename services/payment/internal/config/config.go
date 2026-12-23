package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	GRPCAddr      string
	DatabaseURL   string
	LogLevel      string
	LogFormat     string
	Env           string
	PublicBaseURL string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		GRPCAddr:      getEnv("PAYMENT_GRPC_ADDR", "127.0.0.1:9091"),
		DatabaseURL:   os.Getenv("PAYMENT_DATABASE_URL"),
		LogLevel:      getEnv("PAYMENT_LOG_LEVEL", "info"),
		LogFormat:     getEnv("PAYMENT_LOG_FORMAT", "text"),
		Env:           getEnv("PAYMENT_ENV", "production"),
		PublicBaseURL: getEnv("PUBLIC_BASE_URL", "http://localhost:3000"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("PAYMENT_DATABASE_URL is required")
	}

	return cfg, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}
