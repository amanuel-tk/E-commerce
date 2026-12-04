package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port              string
	DatabaseURL       string
	RedisAddr         string
	LogLevel          string
	LogFormat         string
	JWTPrivateKeyPath string
	PublicBaseURL     string
	Env               string
}

func LoadConfig() (*Config, error) {

	_ = godotenv.Load()

	cfg := &Config{
		Port:              getEnv("CORE_PORT", "3000"),
		DatabaseURL:       os.Getenv("CORE_DATABASE_URL"),
		RedisAddr:         getEnv("CORE_REDIS_ADDR", "localhost:6379"),
		LogLevel:          getEnv("CORE_LOG_LEVEL", "info"),
		LogFormat:         getEnv("CORE_LOG_FORMAT", "text"),
		JWTPrivateKeyPath: os.Getenv("PRIVATE_KEY_PATH"),
		PublicBaseURL:     getEnv("PUBLIC_BASE_URL", "http://localhost:3000"),
		Env:               getEnv("CORE_ENV", "production"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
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
