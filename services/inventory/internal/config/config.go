package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	GRPCAddr       string
	DatabaseURL    string
	LogLevel       string
	LogFormat      string
	Env            string
	ExpiryBatch    int
	ExpiryInterval time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()
	expiryBatch, err := getEnvInt("INVENTORY_EXPIRY_BATCH", 100)
	if err != nil {
		return nil, err
	}

	expiryInterval, err := getEnvDuration(
		"INVENTORY_EXPIRY_INTERVAL",
		30*time.Second,
	)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		GRPCAddr:       getEnv("INVENTORY_GRPC_ADDR", ":9090"),
		DatabaseURL:    os.Getenv("INVENTORY_DATABASE_URL"),
		LogLevel:       getEnv("INVENTORY_LOG_LEVEL", "info"),
		LogFormat:      getEnv("INVENTORY_LOG_FORMAT", "text"),
		Env:            getEnv("INVENTORY_ENV", "production"),
		ExpiryBatch:    expiryBatch,
		ExpiryInterval: expiryInterval,
	}
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("INVENTORY_DATABASE_URL is required")
	}

	return cfg, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}

	i, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}

	if i <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return i, nil
}

func getEnvDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}

	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}

	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return d, nil
}
