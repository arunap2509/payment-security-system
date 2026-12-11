package anonymizer

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/paymentcryptographydata"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

func TestFlociHSMTokenizerDeterministic(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Floci integration test in -short mode")
	}
	keyARN := os.Getenv("PAYMENT_CRYPTO_KEY_ARN")
	if keyARN == "" {
		t.Skip("PAYMENT_CRYPTO_KEY_ARN not set")
	}
	endpoint := os.Getenv("FLOCI_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://localhost:4566"
	}

	ctx := context.Background()
	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	if err != nil {
		t.Fatalf("load aws config: %v", err)
	}
	client := paymentcryptographydata.NewFromConfig(cfg, func(o *paymentcryptographydata.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})

	tok := NewFlociHSMTokenizer(client, keyARN)
	first, err := tok.TokenizeCard(ctx, "4111111111111111")
	if err != nil {
		t.Fatalf("first TokenizeCard: %v", err)
	}
	second, err := tok.TokenizeCard(ctx, "4111111111111111")
	if err != nil {
		t.Fatalf("second TokenizeCard: %v", err)
	}

	if !strings.HasPrefix(first, constants.TokenPrefixCardV1) {
		t.Fatalf("expected prefix %q, got %q", constants.TokenPrefixCardV1, first)
	}
	if first != second {
		t.Fatalf("expected deterministic token, got %q vs %q", first, second)
	}
}
