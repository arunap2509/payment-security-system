package config

import (
	"os"
	"time"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
)

// Config holds runtime configuration for decision-router.
type Config struct {
	GRPCAddr           string
	FlociEndpoint      string
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	RedisAddr          string
	MLClassifierURL    string
	OTLPEndpoint       string
	ShutdownTimeout    time.Duration
}

// Load reads environment variables into a Config with defaults.
func Load() Config {
	return Config{
		GRPCAddr:           envOr("DR_GRPC_ADDR", constants.DefaultGRPCAddr),
		FlociEndpoint:      envOr("FLOCI_ENDPOINT", "http://localhost:4566"),
		AWSRegion:          envOr("AWS_DEFAULT_REGION", "us-east-1"),
		AWSAccessKeyID:     envOr("AWS_ACCESS_KEY_ID", "test"),
		AWSSecretAccessKey: envOr("AWS_SECRET_ACCESS_KEY", "test"),
		RedisAddr:          envOr("REDIS_ADDR", "localhost:6379"),
		MLClassifierURL:    envOr("ML_CLASSIFIER_URL", constants.DefaultMLClassifierURL),
		OTLPEndpoint:       envOr("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318"),
		ShutdownTimeout:    10 * time.Second,
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
