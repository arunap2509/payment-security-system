package redact

import (
	"encoding/json"
	"log/slog"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// RedactedString wraps sensitive PII so formatting, JSON marshaling, and slog never emit raw values.
type RedactedString string

func (r RedactedString) String() string {
	return constants.RedactedMask
}

func (r RedactedString) GoString() string {
	return constants.RedactedMask
}

func (r RedactedString) MarshalJSON() ([]byte, error) {
	return json.Marshal(constants.RedactedMask)
}

func (r RedactedString) LogValue() slog.Value {
	return slog.StringValue(constants.RedactedMask)
}

// Expose returns the underlying raw string strictly for intentional cryptography or vault encryption.
func (r RedactedString) Expose() string {
	return string(r)
}
