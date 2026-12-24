-- +goose Up
CREATE UNIQUE INDEX idx_unique_id_creator_id ON audiences(id, creator_id);

CREATE TABLE campaigns (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    creator_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    audience_id BIGINT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash BYTEA NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('Draft','Scheduled','Active','Completed','Cancelled')),
    mode TEXT NOT NULL DEFAULT 'real' CHECK (mode IN ('real', 'sandbox')),
    message_type TEXT NOT NULL CHECK (message_type IN ('text','photo','video','video_note','voice','audio','document','animation')),
    message_text TEXT,
    message_file_id TEXT,
    message_caption TEXT,
    scheduled_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CHECK (
        (status = 'Draft' AND started_at IS NULL AND closed_at IS NULL AND scheduled_at IS NULL)
        OR
        (status = 'Scheduled' AND started_at IS NULL AND closed_at IS NULL AND scheduled_at IS NOT NULL)
        OR
        (status = 'Active' AND started_at IS NOT NULL AND closed_at IS NULL)
        OR
        (status = 'Completed' AND started_at IS NOT NULL AND closed_at IS NOT NULL)
        OR
        (status = 'Cancelled' AND closed_at IS NOT NULL)
        ),
    
    CHECK (started_at >= created_at),
    CHECK (closed_at >= created_at),
    CHECK (closed_at >= started_at),

    FOREIGN KEY (creator_id, audience_id)
    REFERENCES audiences(creator_id, id)
    ON DELETE CASCADE
);

CREATE UNIQUE INDEX idx_campaigns_creator_id_idempotency_key ON campaigns(creator_id, idempotency_key);


-- +goose Down
DROP TABLE IF EXISTS campaigns;

DROP INDEX idx_unique_id_creator_id;
