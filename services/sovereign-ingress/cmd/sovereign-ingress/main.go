package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/paymentcryptographydata"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/anonymizer"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/collector"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/vault"
)

func main() {
	ctx := context.Background()

	httpAddr := envOr("HTTP_ADDR", ":8080")
	gwAddr := envOr("GW_GRPC_ADDR", "localhost:9090")
	dbURL := envOr("DATABASE_URL", "postgres://sovereign:sovereign_dev@localhost:5432/pii_vault?sslmode=disable")
	region := envOr("REGION", constants.DefaultHomeRegion)
	flociEndpoint := envOr("FLOCI_ENDPOINT", "http://localhost:4566")
	awsRegion := envOr("AWS_DEFAULT_REGION", "us-east-1")
	kmsAlias := envOr("KMS_KEY_ALIAS", "alias/pii-vault-master")
	macKeyARN := os.Getenv("PAYMENT_CRYPTO_KEY_ARN")
	if macKeyARN == "" {
		log.Fatal("PAYMENT_CRYPTO_KEY_ARN is required (run make infra-bootstrap)")
	}

	poolCfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		log.Fatalf("parse db url: %v", err)
	}
	poolCfg.MaxConns = 20
	poolCfg.MinConns = 2

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(awsRegion),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			envOr("AWS_ACCESS_KEY_ID", "test"),
			envOr("AWS_SECRET_ACCESS_KEY", "test"),
			"",
		)),
	)
	if err != nil {
		log.Fatalf("load aws config: %v", err)
	}

	kmsClient := kms.NewFromConfig(awsCfg, func(o *kms.Options) {
		o.BaseEndpoint = aws.String(flociEndpoint)
	})
	pcpClient := paymentcryptographydata.NewFromConfig(awsCfg, func(o *paymentcryptographydata.Options) {
		o.BaseEndpoint = aws.String(flociEndpoint)
	})

	conn, err := grpc.NewClient(gwAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("dial gw-stub %s: %v", gwAddr, err)
	}
	defer conn.Close()

	h := collector.NewHandler(
		anonymizer.NewFlociHSMTokenizer(pcpClient, macKeyARN),
		vault.NewPostgresVault(pool, kmsClient, kmsAlias),
		sovereignv1.NewGlobalGatewayStubClient(conn),
		region,
	)

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	r.With(middleware.Timeout(constants.ControlPlaneSLACap)).Post("/v1/enroll", h.HandleEnroll)

	log.Printf("sovereign-ingress listening on %s (gw=%s, floci=%s)", httpAddr, gwAddr, flociEndpoint)
	if err := http.ListenAndServe(httpAddr, r); err != nil {
		log.Fatalf("http server: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
