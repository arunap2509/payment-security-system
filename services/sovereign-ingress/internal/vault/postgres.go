package vault

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	kmstypes "github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// IdentityInput carries PII to be envelope-encrypted and stored on enrollment.
type IdentityInput struct {
	AccountToken   string
	CardToken      string
	HomeRegion     string
	HolderName     string
	PhoneE164      string
	Email          string
	FCMDeviceToken string
	PANLast4       string
}

// IdentityOutput carries decrypted PII returned strictly for in-country notification resolution.
type IdentityOutput struct {
	AccountToken   string `json:"account_token"`
	HomeRegion     string `json:"home_region"`
	HolderName     string `json:"holder_name"`
	PhoneE164      string `json:"phone_e164"`
	Email          string `json:"email"`
	FCMDeviceToken string `json:"fcm_device_token,omitempty"`
	PANLast4       string `json:"pan_last4"`
}

type sealedPIIPayload struct {
	HolderName     string `json:"holder_name"`
	PhoneE164      string `json:"phone_e164"`
	Email          string `json:"email"`
	FCMDeviceToken string `json:"fcm_device_token,omitempty"`
	PANLast4       string `json:"pan_last4"`
}

// Repository defines storage operations for the sovereign PII vault.
type Repository interface {
	Upsert(ctx context.Context, rec IdentityInput) (string, error)
	GetByAccountToken(ctx context.Context, accountToken string) (*IdentityOutput, error)
}

// KMSClient abstracts AWS KMS operations needed for envelope encryption.
type KMSClient interface {
	GenerateDataKey(ctx context.Context, params *kms.GenerateDataKeyInput, optFns ...func(*kms.Options)) (*kms.GenerateDataKeyOutput, error)
	Decrypt(ctx context.Context, params *kms.DecryptInput, optFns ...func(*kms.Options)) (*kms.DecryptOutput, error)
}

// PostgresVault persists KMS envelope-encrypted PII in PostgreSQL.
type PostgresVault struct {
	pool     *pgxpool.Pool
	kms      KMSClient
	keyAlias string
}

// NewPostgresVault constructs a PostgresVault backed by pgxpool and KMS.
func NewPostgresVault(pool *pgxpool.Pool, kmsClient KMSClient, keyAlias string) *PostgresVault {
	return &PostgresVault{
		pool:     pool,
		kms:      kmsClient,
		keyAlias: keyAlias,
	}
}

// Upsert stores encrypted PII idempotently by card_token, returning the canonical account_token.
func (v *PostgresVault) Upsert(ctx context.Context, rec IdentityInput) (string, error) {
	var existingAccount string
	err := v.pool.QueryRow(ctx,
		`SELECT account_token FROM pii_identities WHERE card_token = $1`,
		rec.CardToken,
	).Scan(&existingAccount)
	if err == nil {
		return existingAccount, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("lookup card_token: %w", err)
	}

	kmsCtx, cancel := context.WithTimeout(ctx, constants.DefaultFlociTimeout)
	defer cancel()

	dekOut, err := v.kms.GenerateDataKey(kmsCtx, &kms.GenerateDataKeyInput{
		KeyId:   aws.String(v.keyAlias),
		KeySpec: kmstypes.DataKeySpecAes256,
	})
	if err != nil {
		return "", fmt.Errorf("kms generate data key: %w", err)
	}
	defer clearBytes(dekOut.Plaintext)

	plaintext, err := json.Marshal(sealedPIIPayload{
		HolderName:     rec.HolderName,
		PhoneE164:      rec.PhoneE164,
		Email:          rec.Email,
		FCMDeviceToken: rec.FCMDeviceToken,
		PANLast4:       rec.PANLast4,
	})
	if err != nil {
		return "", fmt.Errorf("marshal pii payload: %w", err)
	}

	nonce, ciphertext, err := encryptAESGCM(dekOut.Plaintext, plaintext)
	if err != nil {
		return "", err
	}

	kmsKeyID := v.keyAlias
	if dekOut.KeyId != nil && *dekOut.KeyId != "" {
		kmsKeyID = *dekOut.KeyId
	}

	var storedAccount string
	err = v.pool.QueryRow(ctx,
		`INSERT INTO pii_identities (account_token, card_token, home_region, kms_key_id, encrypted_dek, nonce, ciphertext)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (card_token) DO NOTHING
		 RETURNING account_token`,
		rec.AccountToken, rec.CardToken, rec.HomeRegion, kmsKeyID, dekOut.CiphertextBlob, nonce, ciphertext,
	).Scan(&storedAccount)
	if errors.Is(err, pgx.ErrNoRows) {
		// Concurrent enrollment won the race; read canonical account_token.
		if err := v.pool.QueryRow(ctx,
			`SELECT account_token FROM pii_identities WHERE card_token = $1`,
			rec.CardToken,
		).Scan(&storedAccount); err != nil {
			return "", fmt.Errorf("fetch concurrent account_token: %w", err)
		}
		return storedAccount, nil
	}
	if err != nil {
		return "", fmt.Errorf("insert pii_identities: %w", err)
	}
	return storedAccount, nil
}

// GetByAccountToken fetches only required columns and decrypts the PII payload via KMS.
func (v *PostgresVault) GetByAccountToken(ctx context.Context, accountToken string) (*IdentityOutput, error) {
	var (
		homeRegion   string
		encryptedDEK []byte
		nonce        []byte
		ciphertext   []byte
	)
	err := v.pool.QueryRow(ctx,
		`SELECT home_region, encrypted_dek, nonce, ciphertext FROM pii_identities WHERE account_token = $1`,
		accountToken,
	).Scan(&homeRegion, &encryptedDEK, &nonce, &ciphertext)
	if err != nil {
		return nil, fmt.Errorf("select pii_identities: %w", err)
	}

	kmsCtx, cancel := context.WithTimeout(ctx, constants.DefaultFlociTimeout)
	defer cancel()

	decOut, err := v.kms.Decrypt(kmsCtx, &kms.DecryptInput{
		CiphertextBlob: encryptedDEK,
	})
	if err != nil {
		return nil, fmt.Errorf("kms decrypt dek: %w", err)
	}
	defer clearBytes(decOut.Plaintext)

	plaintext, err := decryptAESGCM(decOut.Plaintext, nonce, ciphertext)
	if err != nil {
		return nil, err
	}

	var payload sealedPIIPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return nil, fmt.Errorf("unmarshal pii payload: %w", err)
	}

	return &IdentityOutput{
		AccountToken:   accountToken,
		HomeRegion:     homeRegion,
		HolderName:     payload.HolderName,
		PhoneE164:      payload.PhoneE164,
		Email:          payload.Email,
		FCMDeviceToken: payload.FCMDeviceToken,
		PANLast4:       payload.PANLast4,
	}, nil
}

func encryptAESGCM(key, plaintext []byte) ([]byte, []byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, fmt.Errorf("aes new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, fmt.Errorf("aes new gcm: %w", err)
	}
	nonce := make([]byte, constants.AESGCMNonceBytes)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("generate nonce: %w", err)
	}
	return nonce, gcm.Seal(nil, nonce, plaintext, nil), nil
}

func decryptAESGCM(key, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("aes new gcm: %w", err)
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("aes gcm open: %w", err)
	}
	return plaintext, nil
}

func clearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
