package anonymizer

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/paymentcryptographydata"
	pcptypes "github.com/aws/aws-sdk-go-v2/service/paymentcryptographydata/types"
	"go.opentelemetry.io/otel"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// Tokenizer derives deterministic opaque card tokens inside an HSM boundary.
type Tokenizer interface {
	TokenizeCard(ctx context.Context, rawIdentifier string) (string, error)
}

// MacClient abstracts AWS Payment Cryptography Data Plane GenerateMac calls.
type MacClient interface {
	GenerateMac(ctx context.Context, params *paymentcryptographydata.GenerateMacInput, optFns ...func(*paymentcryptographydata.Options)) (*paymentcryptographydata.GenerateMacOutput, error)
}

// FlociHSMTokenizer tokenizes card numbers or wallet tokens via Floci Payment Cryptography.
type FlociHSMTokenizer struct {
	client MacClient
	keyARN string
}

// NewFlociHSMTokenizer creates an HSM tokenizer pinned to the given key ARN.
func NewFlociHSMTokenizer(client MacClient, keyARN string) *FlociHSMTokenizer {
	return &FlociHSMTokenizer{
		client: client,
		keyARN: keyARN,
	}
}

// TokenizeCard computes a key-versioned deterministic card_token without exposing key material.
func (t *FlociHSMTokenizer) TokenizeCard(ctx context.Context, rawIdentifier string) (string, error) {
	ctx, span := otel.Tracer(constants.TracerName).Start(ctx, "anonymizer.GenerateMac")
	defer span.End()

	hsmCtx, cancel := context.WithTimeout(ctx, constants.DefaultFlociTimeout)
	defer cancel()

	out, err := t.client.GenerateMac(hsmCtx, &paymentcryptographydata.GenerateMacInput{
		KeyIdentifier: aws.String(t.keyARN),
		MessageData:   aws.String(hex.EncodeToString([]byte(rawIdentifier))),
		GenerationAttributes: &pcptypes.MacAttributesMemberAlgorithm{
			Value: pcptypes.MacAlgorithmHmac,
		},
	})
	if err != nil {
		return "", fmt.Errorf("hsm generate mac: %w", err)
	}
	if out.Mac == nil || *out.Mac == "" {
		return "", fmt.Errorf("hsm returned empty mac")
	}

	return constants.TokenPrefixCardV1 + strings.ToLower(*out.Mac), nil
}
