package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	GRPCAddr    string
	DatabaseURL string
	LogLevel    string
	LogFormat   string
	Env         string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		GRPCAddr:    getEnv("INVENTORY_GRPC_ADDR", ":9090"),
		DatabaseURL: os.Getenv("INVENTORY_DATABASE_URL"),
		LogLevel:    getEnv("INVENTORY_LOG_LEVEL", "info"),
		LogFormat:   getEnv("INVENTORY_LOG_FORMAT", "text"),
		Env:         getEnv("INVENTORY_ENV", "production"),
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
