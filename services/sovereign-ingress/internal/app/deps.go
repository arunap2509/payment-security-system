package app

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/paymentcryptographydata"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/anonymizer"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/collector"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/config"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/vault"
)

// Dependencies holds wired external clients and the HTTP handler.
type Dependencies struct {
	Handler *collector.Handler
	pool    *pgxpool.Pool
	grpc    *grpc.ClientConn
}

// New initializes Postgres, Floci AWS clients, and the gRPC gateway connection.
func New(ctx context.Context, cfg config.Config) (*Dependencies, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse db url: %w", err)
	}
	poolCfg.MaxConns = 20
	poolCfg.MinConns = 2

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.AWSRegion),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.AWSAccessKeyID,
			cfg.AWSSecretAccessKey,
			"",
		)),
	)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	kmsClient := kms.NewFromConfig(awsCfg, func(o *kms.Options) {
		o.BaseEndpoint = aws.String(cfg.FlociEndpoint)
	})
	pcpClient := paymentcryptographydata.NewFromConfig(awsCfg, func(o *paymentcryptographydata.Options) {
		o.BaseEndpoint = aws.String(cfg.FlociEndpoint)
	})

	conn, err := grpc.NewClient(
		cfg.GatewayAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("dial gateway %s: %w", cfg.GatewayAddr, err)
	}

	handler := collector.NewHandler(
		anonymizer.NewFlociHSMTokenizer(pcpClient, cfg.PaymentCryptoKeyARN),
		vault.NewPostgresVault(pool, kmsClient, cfg.KMSKeyAlias),
		sovereignv1.NewGlobalGatewayStubClient(conn),
		cfg.Region,
	)

	return &Dependencies{
		Handler: handler,
		pool:    pool,
		grpc:    conn,
	}, nil
}

// Close releases database and gRPC connections.
func (d *Dependencies) Close() {
	if d.grpc != nil {
		_ = d.grpc.Close()
	}
	if d.pool != nil {
		d.pool.Close()
	}
}
