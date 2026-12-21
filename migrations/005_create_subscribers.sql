-- +goose Up
CREATE TABLE subscribers (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    telegram_user_id BIGINT UNIQUE NOT NULL,
    type TEXT CHECK (type IN ('real', 'virtual')) DEFAULT 'real' NOT NULL,
    is_blocked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE IF EXISTS subscribers;
