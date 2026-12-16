package app

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/config"
)

func TestBuildGatewayCredentials(t *testing.T) {
	t.Run("defaults to insecure when mTLS is not configured", func(t *testing.T) {
		creds, err := buildGatewayCredentials(config.Config{})
		if err != nil {
			t.Fatalf("buildGatewayCredentials: %v", err)
		}
		if creds.Info().SecurityProtocol != "insecure" {
			t.Fatalf("SecurityProtocol = %q, want insecure", creds.Info().SecurityProtocol)
		}
	})

	t.Run("loads TLS 1.3 mTLS credentials when CA and client cert/key are provided", func(t *testing.T) {
		dir := t.TempDir()
		caPath, certPath, keyPath := writeTestCerts(t, dir)

		creds, err := buildGatewayCredentials(config.Config{
			GatewayTLSCA:         caPath,
			GatewayTLSCert:       certPath,
			GatewayTLSKey:        keyPath,
			GatewayTLSServerName: "global-api-gw",
		})
		if err != nil {
			t.Fatalf("buildGatewayCredentials mTLS: %v", err)
		}
		if creds.Info().SecurityProtocol != "tls" {
			t.Fatalf("SecurityProtocol = %q, want tls", creds.Info().SecurityProtocol)
		}
	})

	t.Run("fails closed on missing CA file", func(t *testing.T) {
		if _, err := buildGatewayCredentials(config.Config{
			GatewayTLSCA:   "/nonexistent/ca.crt",
			GatewayTLSCert: "/nonexistent/client.crt",
			GatewayTLSKey:  "/nonexistent/client.key",
		}); err == nil {
			t.Fatal("expected error for missing CA cert")
		}
	})
}

func writeTestCerts(t *testing.T, dir string) (string, string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})

	caPath := filepath.Join(dir, "ca.crt")
	certPath := filepath.Join(dir, "client.crt")
	keyPath := filepath.Join(dir, "client.key")
	if err := os.WriteFile(caPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return caPath, certPath, keyPath
}
