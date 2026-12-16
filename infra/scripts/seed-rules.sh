#!/usr/bin/env bash
set -euo pipefail

CONTAINER="${REDIS_CONTAINER:-pss-redis}"

echo "==> Seeding deterministic Risk Ops rules into Redis (${CONTAINER})..."

docker exec -i "${CONTAINER}" redis-cli >/dev/null <<'EOF'
DEL cfg:blocked_mccs cfg:denylist_merchants cfg:blocked_regions cfg:rule_thresholds

SADD cfg:blocked_mccs 7995 7800 7801 7802 5967 5966 5962 4829 6051 6211 6540 7273 5122 5912 5993 5933 7297 7322 9223 9406

SADD cfg:denylist_merchants mrc_fraud_casino_01 mrc_fraud_casino_02 mrc_fraud_casino_03 mrc_fraud_crypto_01 mrc_fraud_crypto_02 mrc_fraud_crypto_03 mrc_fraud_crypto_04 mrc_fraud_crypto_05 mrc_compromised_pos_01 mrc_compromised_pos_02 mrc_compromised_pos_03 mrc_compromised_pos_04 mrc_compromised_pos_05 mrc_compromised_pos_06 mrc_compromised_pos_07 mrc_compromised_pos_08 mrc_compromised_pos_09 mrc_compromised_pos_10 mrc_shell_ecom_01 mrc_shell_ecom_02 mrc_shell_ecom_03 mrc_shell_ecom_04 mrc_shell_ecom_05 mrc_shell_ecom_06 mrc_shell_ecom_07

SADD cfg:blocked_regions KP IR SY CU RU BY MM VE ZW SD

HSET cfg:rule_thresholds max_swipes_10m 5 max_spend_1h_minor 500000 max_single_tx_minor 2500000 max_travel_kmh 900 high_amount_ecom_minor 100000
EOF

echo "cfg:blocked_mccs:       $(docker exec "${CONTAINER}" redis-cli SCARD cfg:blocked_mccs) entries"
echo "cfg:denylist_merchants: $(docker exec "${CONTAINER}" redis-cli SCARD cfg:denylist_merchants) entries"
echo "cfg:blocked_regions:    $(docker exec "${CONTAINER}" redis-cli SCARD cfg:blocked_regions) entries"
echo "cfg:rule_thresholds:    $(docker exec "${CONTAINER}" redis-cli HLEN cfg:rule_thresholds) fields"
