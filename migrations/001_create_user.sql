-- +goose Up
CREATE TABLE users (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name TEXT NOT NULL,
    email TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    role TEXT DEFAULT 'demo' CHECK (role IN ('demo', 'full', 'admin')) NOT NULL,
    telegram_user_id BIGINT
);

-- +goose Down
DROP TABLE IF EXISTS users;
