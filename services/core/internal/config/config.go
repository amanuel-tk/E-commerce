package config

import (
	"fmt"
	"os"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                string
	DatabaseURL         string
	RedisAddr           string
	LogLevel            string
	LogFormat           string
	JWTPrivateKeyPath   string
	PublicBaseURL       string
	Env                 string
	InventoryGRPCAddr   string
	InventoryRPCTimeout time.Duration
	PaymentGRPCAddr     string
	PaymentRPCTimeout   time.Duration
}

func LoadConfig() (*Config, error) {
	_ = godotenv.Load()

	inventoryTimeout, err := getEnvDuration("CORE_INVENTORY_RPC_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	paymentTimeout, err := time.ParseDuration(getEnv("CORE_PAYMENT_RPC_TIMEOUT", "5s"))
	if err != nil {
		return nil, fmt.Errorf("CORE_PAYMENT_RPC_TIMEOUT: %w", err)
	}

	if paymentTimeout <= 0 {
		return nil, fmt.Errorf("CORE_PAYMENT_RPC_TIMEOUT must be positive")
	}

	cfg := &Config{
		Port:                getEnv("CORE_PORT", "3000"),
		DatabaseURL:         os.Getenv("CORE_DATABASE_URL"),
		RedisAddr:           getEnv("CORE_REDIS_ADDR", "localhost:6379"),
		LogLevel:            getEnv("CORE_LOG_LEVEL", "info"),
		LogFormat:           getEnv("CORE_LOG_FORMAT", "text"),
		JWTPrivateKeyPath:   os.Getenv("PRIVATE_KEY_PATH"),
		PublicBaseURL:       getEnv("PUBLIC_BASE_URL", "http://localhost:3000"),
		Env:                 getEnv("CORE_ENV", "production"),
		InventoryGRPCAddr:   getEnv("CORE_INVENTORY_GRPC_ADDR", "127.0.0.1:9090"),
		InventoryRPCTimeout: inventoryTimeout,
		PaymentGRPCAddr:     getEnv("CORE_PAYMENT_GRPC_ADDR", "127.0.0.1:9091"),
		PaymentRPCTimeout:   paymentTimeout,
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("CORE_DATABASE_URL is required")
	}

	if cfg.JWTPrivateKeyPath == "" {
		return nil, fmt.Errorf("PRIVATE_KEY_PATH is required")
	}

	return cfg, nil
}

func getEnv(key string, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return defaultValue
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
