#!/usr/bin/env bash
set -euo pipefail

CERT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/certs"
mkdir -p "${CERT_DIR}"

if [[ -f "${CERT_DIR}/ca.crt" && -f "${CERT_DIR}/envoy.crt" && -f "${CERT_DIR}/ingress.crt" ]]; then
  echo "Dev mTLS certificates already exist in ${CERT_DIR} (delete directory to regenerate)"
  exit 0
fi

# 1. Local Dev Root CA
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -keyout "${CERT_DIR}/ca.key" \
  -out "${CERT_DIR}/ca.crt" \
  -subj "/CN=PSS-Local-Dev-CA" >/dev/null 2>&1

# 2. Envoy Server Cert (global-api-gw)
cat > "${CERT_DIR}/envoy.ext" <<'EOF'
subjectAltName=DNS:global-api-gw,DNS:localhost,IP:127.0.0.1
extendedKeyUsage=serverAuth
EOF
openssl req -newkey rsa:2048 -nodes \
  -keyout "${CERT_DIR}/envoy.key" \
  -out "${CERT_DIR}/envoy.csr" \
  -subj "/CN=global-api-gw" >/dev/null 2>&1
openssl x509 -req -in "${CERT_DIR}/envoy.csr" \
  -CA "${CERT_DIR}/ca.crt" -CAkey "${CERT_DIR}/ca.key" -CAcreateserial \
  -out "${CERT_DIR}/envoy.crt" -days 365 -extfile "${CERT_DIR}/envoy.ext" >/dev/null 2>&1

# 3. Sovereign Ingress Client Cert
cat > "${CERT_DIR}/ingress.ext" <<'EOF'
subjectAltName=DNS:sovereign-ingress,DNS:localhost
extendedKeyUsage=clientAuth
EOF
openssl req -newkey rsa:2048 -nodes \
  -keyout "${CERT_DIR}/ingress.key" \
  -out "${CERT_DIR}/ingress.csr" \
  -subj "/CN=sovereign-ingress" >/dev/null 2>&1
openssl x509 -req -in "${CERT_DIR}/ingress.csr" \
  -CA "${CERT_DIR}/ca.crt" -CAkey "${CERT_DIR}/ca.key" -CAcreateserial \
  -out "${CERT_DIR}/ingress.crt" -days 365 -extfile "${CERT_DIR}/ingress.ext" >/dev/null 2>&1

rm -f "${CERT_DIR}"/*.csr "${CERT_DIR}"/*.ext "${CERT_DIR}"/*.srl
chmod 600 "${CERT_DIR}"/*.key
chmod 644 "${CERT_DIR}"/*.crt

echo "Generated dev mTLS certificates in ${CERT_DIR}"
