-- +goose Up
CREATE TABLE delivery_tasks (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    campaign_id BIGINT NOT NULL REFERENCES campaigns(id),
    subscriber_id BIGINT NOT NULL REFERENCES subscribers(id),
    status TEXT NOT NULL CHECK (status IN ('Pending', 'Processing','Retry','Sent','Skipped','Failed')),
    attempt_count INT NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT current_timestamp,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    result_reason TEXT,

    UNIQUE (campaign_id, subscriber_id),

    CHECK (
       (status = 'Pending' AND finished_at IS NULL)
       OR
       (status = 'Processing' AND started_at IS NOT NULL AND finished_at IS NULL)
       OR
       (status = 'Retry' AND started_at IS NOT NULL AND finished_at IS NULL)
       OR
       (status = 'Sent' AND started_at IS NOT NULL AND finished_at IS NOT NULL)
       OR
       (status = 'Skipped' AND finished_at IS NOT NULL)
       OR 
       (status = 'Failed' AND finished_at IS NOT NULL)
    ),

    CHECK (started_at >= created_at),
    CHECK (finished_at >= started_at),
    CHECK (finished_at >= created_at),

    CHECK (
        (status IN ('Failed', 'Skipped') AND result_reason IS NOT NULL)
        OR
        (status NOT IN ('Failed', 'Skipped') AND result_reason IS NULL)
    )
);

-- +goose Down
DROP TABLE IF EXISTS delivery_tasks;