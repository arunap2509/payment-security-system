-- +goose Up
CREATE TABLE IF NOT EXISTS pii_identities (
    account_token VARCHAR(64) PRIMARY KEY,
    card_token    VARCHAR(68) UNIQUE NOT NULL,
    home_region   VARCHAR(8)  NOT NULL,
    kms_key_id    VARCHAR(128) NOT NULL,
    encrypted_dek BYTEA       NOT NULL,
    nonce         BYTEA       NOT NULL,
    ciphertext    BYTEA       NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS pii_identities;
