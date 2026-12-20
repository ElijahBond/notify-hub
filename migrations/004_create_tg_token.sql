-- +goose Up
CREATE TABLE tg_token (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    creator_id BIGINT UNIQUE NOT NULL REFERENCES users(id),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW()+ INTERVAL '30 minutes'),
    token_hash BYTEA UNIQUE NOT NULL
);

ALTER TABLE users 
ADD CONSTRAINT  users_telegram_user_id_unique
UNIQUE (telegram_user_id);

-- +goose Down
DROP TABLE IF EXISTS tg_token;
ALTER TABLE users
DROP CONSTRAINT IF EXISTS users_telegram_user_id_unique;