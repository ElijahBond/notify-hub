-- +goose Up
ALTER TABLE delivery_tasks
ADD COLUMN lease_token UUID,
ADD COLUMN lease_until TIMESTAMPTZ,
ADD COLUMN attempt_in_progress BOOLEAN NOT NULL DEFAULT FALSE,
ADD CONSTRAINT delivery_tasks_check_lease_token_lease_until CHECK (
    (status = 'Processing' AND lease_token IS NOT NULL AND lease_until IS NOT NULL)
    OR
    (status <> 'Processing' AND lease_token IS NULL AND lease_until IS NULL)
),
ADD CONSTRAINT delivery_tasks_check_attempt_in_progress CHECK (
    status = 'Processing' OR attempt_in_progress = FALSE
);

CREATE INDEX idx_delivery_tasks_pending_id
ON delivery_tasks (id)
WHERE status = 'Pending';

CREATE INDEX idx_delivery_tasks_lease_until
ON delivery_tasks (lease_until)
WHERE status = 'Processing'; 

-- +goose Down
DROP INDEX idx_delivery_tasks_pending_id;
DROP INDEX idx_delivery_tasks_lease_until;

ALTER TABLE delivery_tasks
DROP COLUMN lease_token,
DROP COLUMN lease_until,
DROP COLUMN attempt_in_progress;