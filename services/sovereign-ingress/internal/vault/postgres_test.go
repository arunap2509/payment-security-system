package vault

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresVaultUpsertAndDecrypt(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Postgres/Floci integration test in -short mode")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://sovereign:sovereign_dev@localhost:5432/pii_vault?sslmode=disable"
	}
	endpoint := os.Getenv("FLOCI_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://localhost:4566"
	}
	kmsAlias := os.Getenv("KMS_KEY_ALIAS")
	if kmsAlias == "" {
		kmsAlias = "alias/pii-vault-master"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	if err != nil {
		t.Fatalf("load aws config: %v", err)
	}
	kmsClient := kms.NewFromConfig(cfg, func(o *kms.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})

	v := NewPostgresVault(pool, kmsClient, kmsAlias)
	acct1 := "acct_" + uuid.NewString()
	cardTok := "crd_v1_test_" + uuid.NewString()

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM pii_identities WHERE card_token = $1`, cardTok)
	})

	gotAcct, err := v.Upsert(ctx, IdentityInput{
		AccountToken:   acct1,
		CardToken:      cardTok,
		HomeRegion:     "IN",
		HolderName:     "Arun",
		PhoneE164:      "+919876543210",
		Email:          "arun@example.com",
		FCMDeviceToken: "fcm_tok_1",
		PANLast4:       "1111",
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if gotAcct != acct1 {
		t.Fatalf("got account %q, want %q", gotAcct, acct1)
	}

	// Verify ciphertext in Postgres does not contain plaintext phone or name.
	var rawCipher []byte
	if err := pool.QueryRow(ctx, `SELECT ciphertext FROM pii_identities WHERE account_token = $1`, acct1).Scan(&rawCipher); err != nil {
		t.Fatalf("read ciphertext: %v", err)
	}
	if bytes.Contains(rawCipher, []byte("+919876543210")) || bytes.Contains(rawCipher, []byte("Arun")) {
		t.Fatalf("ciphertext contains plaintext PII")
	}

	// Verify idempotent retry with different candidate account_token returns original account_token.
	retryAcct, err := v.Upsert(ctx, IdentityInput{
		AccountToken: "acct_" + uuid.NewString(),
		CardToken:    cardTok,
		HomeRegion:   "IN",
		HolderName:   "Arun",
		PhoneE164:    "+919876543210",
		Email:        "arun@example.com",
		PANLast4:     "1111",
	})
	if err != nil {
		t.Fatalf("retry Upsert: %v", err)
	}
	if retryAcct != acct1 {
		t.Fatalf("retry returned %q, want original %q", retryAcct, acct1)
	}

	// Verify GetByAccountToken decrypts back to original values.
	out, err := v.GetByAccountToken(ctx, acct1)
	if err != nil {
		t.Fatalf("GetByAccountToken: %v", err)
	}
	if out.PhoneE164 != "+919876543210" || out.HolderName != "Arun" || out.PANLast4 != "1111" {
		t.Fatalf("unexpected decrypted output: %+v", out)
	}
}
