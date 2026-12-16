package config

import "testing"

func TestValidateIngressRejectsPartialMTLS(t *testing.T) {
	cfg := Config{
		PaymentCryptoKeyARN: "arn:aws:payment-cryptography:us-east-1:000000000000:key/test",
		GatewayTLSCA:        "/tmp/ca.crt",
	}
	if err := cfg.ValidateIngress(); err == nil {
		t.Fatal("expected ValidateIngress to fail when only GW_TLS_CA is set without cert/key")
	}

	cfg.GatewayTLSCert = "/tmp/client.crt"
	cfg.GatewayTLSKey = "/tmp/client.key"
	if err := cfg.ValidateIngress(); err != nil {
		t.Fatalf("expected valid full mTLS config, got %v", err)
	}
}
