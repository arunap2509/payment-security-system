package redact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactedStringMasksAllOutputs(t *testing.T) {
	secret := RedactedString("4111111111111111")

	if got := fmt.Sprintf("%v", secret); strings.Contains(got, "4111") {
		t.Fatalf("fmt %%v leaked secret: %q", got)
	}
	if got := fmt.Sprintf("%#v", secret); strings.Contains(got, "4111") {
		t.Fatalf("fmt %%#v leaked secret: %q", got)
	}

	rawJSON, err := json.Marshal(secret)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if strings.Contains(string(rawJSON), "4111") {
		t.Fatalf("json.Marshal leaked secret: %s", rawJSON)
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.Info("enroll", slog.Any("card", secret))
	if strings.Contains(buf.String(), "4111") {
		t.Fatalf("slog leaked secret: %s", buf.String())
	}

	if got := secret.Expose(); got != "4111111111111111" {
		t.Fatalf("Expose() = %q, want original", got)
	}
}
