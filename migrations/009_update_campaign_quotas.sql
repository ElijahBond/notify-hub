-- +goose Up
ALTER TABLE campaigns
ADD COLUMN counts_toward_daily_quota BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE campaigns
DROP CONSTRAINT campaigns_creator_id_audience_id_fkey;

ALTER TABLE campaigns
ADD CONSTRAINT campaigns_creator_id_audience_id_fkey
FOREIGN KEY (creator_id, audience_id)
REFERENCES audiences(creator_id, id)
ON DELETE RESTRICT;


-- +goose Down
ALTER TABLE campaigns
DROP COLUMN counts_toward_daily_quota;

ALTER TABLE campaigns
DROP CONSTRAINT campaigns_creator_id_audience_id_fkey;

ALTER TABLE campaigns
ADD CONSTRAINT campaigns_creator_id_audience_id_fkey
FOREIGN KEY (creator_id, audience_id)
REFERENCES audiences(creator_id, id)
ON DELETE CASCADE;