package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	HTTPAddr             string
	GatewayAddr          string
	GatewayTLSCA         string
	GatewayTLSCert       string
	GatewayTLSKey        string
	GatewayTLSServerName string
	InCountryRedisAddr   string
	DatabaseURL          string
	MigrationsDir        string
	Region               string
	FlociEndpoint        string
	AWSRegion            string
	AWSAccessKeyID       string
	AWSSecretAccessKey   string
	KMSKeyAlias          string
	PaymentCryptoKeyARN  string
	StubAddr             string
	StubDelay            time.Duration
	ShutdownTimeout      time.Duration
	OTLPEndpoint         string
}

// Load reads environment variables into a Config struct with defaults.
func Load() Config {
	var stubDelay time.Duration
	if msStr := os.Getenv("STUB_DELAY_MS"); msStr != "" {
		if ms, err := strconv.Atoi(msStr); err == nil && ms > 0 {
			stubDelay = time.Duration(ms) * time.Millisecond
		}
	}

	return Config{
		HTTPAddr:             envOr("HTTP_ADDR", ":8080"),
		GatewayAddr:          envOr("GW_GRPC_ADDR", "localhost:9090"),
		GatewayTLSCA:         os.Getenv("GW_TLS_CA"),
		GatewayTLSCert:       os.Getenv("GW_TLS_CERT"),
		GatewayTLSKey:        os.Getenv("GW_TLS_KEY"),
		GatewayTLSServerName: envOr("GW_TLS_SERVER_NAME", "global-api-gw"),
		InCountryRedisAddr:   envOr("IN_COUNTRY_REDIS_ADDR", "localhost:6379"),
		DatabaseURL:          envOr("DATABASE_URL", "postgres://sovereign:sovereign_dev@localhost:5432/pii_vault?sslmode=disable"),
		MigrationsDir:        os.Getenv("MIGRATIONS_DIR"),
		Region:               envOr("REGION", constants.DefaultHomeRegion),
		FlociEndpoint:        envOr("FLOCI_ENDPOINT", "http://localhost:4566"),
		AWSRegion:            envOr("AWS_DEFAULT_REGION", "us-east-1"),
		AWSAccessKeyID:       envOr("AWS_ACCESS_KEY_ID", "test"),
		AWSSecretAccessKey:   envOr("AWS_SECRET_ACCESS_KEY", "test"),
		KMSKeyAlias:          envOr("KMS_KEY_ALIAS", "alias/pii-vault-master"),
		PaymentCryptoKeyARN:  os.Getenv("PAYMENT_CRYPTO_KEY_ARN"),
		StubAddr:             envOr("GW_STUB_ADDR", ":9090"),
		StubDelay:            stubDelay,
		ShutdownTimeout:      10 * time.Second,
		OTLPEndpoint:         envOr("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318"),
	}
}

// HasGatewayMTLS reports whether any mTLS credential field is configured for the gRPC gateway.
func (c Config) HasGatewayMTLS() bool {
	return c.GatewayTLSCA != "" || c.GatewayTLSCert != "" || c.GatewayTLSKey != ""
}

// ValidateIngress ensures required fields for the sovereign-ingress server are present.
func (c Config) ValidateIngress() error {
	if c.PaymentCryptoKeyARN == "" {
		return fmt.Errorf("PAYMENT_CRYPTO_KEY_ARN is required (run make infra-bootstrap)")
	}
	if c.HasGatewayMTLS() && (c.GatewayTLSCA == "" || c.GatewayTLSCert == "" || c.GatewayTLSKey == "") {
		return fmt.Errorf("GW_TLS_CA, GW_TLS_CERT, and GW_TLS_KEY must all be set when mTLS is enabled")
	}
	return nil
}

// ValidateMigrate ensures MIGRATIONS_DIR is explicitly configured for the migrate runner.
func (c Config) ValidateMigrate() error {
	if c.MigrationsDir == "" {
		return fmt.Errorf("MIGRATIONS_DIR is required (or run via make migrate-up)")
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
