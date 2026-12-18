-- +goose Up
CREATE TABLE audiences (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    creator_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    invite_token TEXT UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE  INDEX idx_audiences_creator_id ON audiences(creator_id);

-- +goose Down
DROP TABLE IF EXISTS audiences;
