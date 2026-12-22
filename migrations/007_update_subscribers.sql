-- +goose Up
ALTER TABLE subscribers
ADD COLUMN block_status_updated_at TIMESTAMPTZ,
ADD COLUMN block_status_update_id BIGINT,
ADD CONSTRAINT subscribers_check_block_status_update_id CHECK ((
   block_status_updated_at IS NOT NULL AND block_status_update_id IS NOT NULL 
) OR (
    block_status_updated_at IS NULL AND block_status_update_id IS NULL AND is_blocked = FALSE
));

-- +goose Down
ALTER TABLE subscribers
DROP CONSTRAINT subscribers_check_block_status_update_id,
DROP COLUMN block_status_updated_at,
DROP COLUMN block_status_update_id;