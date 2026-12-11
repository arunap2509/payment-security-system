-- +goose Up
ALTER TABLE pii_identities ALTER COLUMN card_token TYPE VARCHAR(128);

-- +goose Down
ALTER TABLE pii_identities ALTER COLUMN card_token TYPE VARCHAR(68);
