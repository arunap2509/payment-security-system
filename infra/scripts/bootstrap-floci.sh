#!/usr/bin/env bash
set -euo pipefail

ENDPOINT="${FLOCI_ENDPOINT:-http://localhost:4566}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
ENV_FILE="${ENV_FILE:-.env.local}"

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

echo "==> Waiting for Floci at ${ENDPOINT}..."
for _ in $(seq 1 30); do
  if curl -fsS "${ENDPOINT}/health" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

if ! curl -fsS "${ENDPOINT}/health" >/dev/null 2>&1; then
  echo "ERROR: Floci did not become healthy at ${ENDPOINT}" >&2
  exit 1
fi

KMS_ALIAS="alias/pii-vault-master"
if aws --endpoint-url="$ENDPOINT" kms describe-key --key-id "$KMS_ALIAS" >/dev/null 2>&1; then
  echo "==> KMS alias ${KMS_ALIAS} already exists"
else
  echo "==> Creating KMS key and alias ${KMS_ALIAS}..."
  KMS_KEY_ID=$(aws --endpoint-url="$ENDPOINT" kms create-key \
    --key-spec SYMMETRIC_DEFAULT \
    --description "Sovereign PII Vault Master Key" \
    --query 'KeyMetadata.KeyId' --output text)
  aws --endpoint-url="$ENDPOINT" kms create-alias \
    --alias-name "$KMS_ALIAS" \
    --target-key-id "$KMS_KEY_ID"
fi

MAC_ALIAS="alias/payment-mac-key"
if aws --endpoint-url="$ENDPOINT" payment-cryptography get-alias --alias-name "$MAC_ALIAS" >/dev/null 2>&1; then
  echo "==> Payment Cryptography alias ${MAC_ALIAS} already exists"
  MAC_KEY_ARN=$(aws --endpoint-url="$ENDPOINT" payment-cryptography get-alias \
    --alias-name "$MAC_ALIAS" \
    --query 'Alias.KeyArn' --output text)
else
  echo "==> Creating Payment Cryptography MAC key and alias ${MAC_ALIAS}..."
  MAC_KEY_ARN=$(aws --endpoint-url="$ENDPOINT" payment-cryptography create-key \
    --exportable \
    --key-attributes '{"KeyAlgorithm":"HMAC_SHA256","KeyClass":"SYMMETRIC_KEY","KeyModesOfUse":{"Generate":true,"Verify":true},"KeyUsage":"TR31_M7_HMAC_KEY"}' \
    --query 'Key.KeyArn' --output text)
  aws --endpoint-url="$ENDPOINT" payment-cryptography create-alias \
    --alias-name "$MAC_ALIAS" \
    --key-arn "$MAC_KEY_ARN"
fi

CTI_TABLE="CardTokenIndex"
if aws --endpoint-url="$ENDPOINT" dynamodb describe-table --table-name "$CTI_TABLE" >/dev/null 2>&1; then
  echo "==> DynamoDB table ${CTI_TABLE} already exists"
else
  echo "==> Creating DynamoDB table ${CTI_TABLE}..."
  aws --endpoint-url="$ENDPOINT" dynamodb create-table \
    --table-name "$CTI_TABLE" \
    --attribute-definitions AttributeName=card_token,AttributeType=S \
    --key-schema AttributeName=card_token,KeyType=HASH \
    --billing-mode PAY_PER_REQUEST >/dev/null
fi

cat > "$ENV_FILE" <<EOF
FLOCI_ENDPOINT=${ENDPOINT}
AWS_DEFAULT_REGION=${REGION}
AWS_ACCESS_KEY_ID=test
AWS_SECRET_ACCESS_KEY=test
KMS_KEY_ALIAS=${KMS_ALIAS}
PAYMENT_CRYPTO_KEY_ARN=${MAC_KEY_ARN}
DATABASE_URL=postgres://sovereign:sovereign_dev@localhost:5432/pii_vault?sslmode=disable
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
EOF

echo "==> Floci bootstrap complete. Wrote ${ENV_FILE}"
