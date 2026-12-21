-- +goose Up
CREATE TABLE subscriptions (
    id BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    subscriber_id BIGINT NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE,
    audience_id BIGINT NOT NULL REFERENCES audiences(id) ON DELETE CASCADE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    subscribed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    unsubscribed_at TIMESTAMPTZ,

    CHECK (
        (is_active IS TRUE AND unsubscribed_at IS NULL)
        OR 
        (is_active IS FALSE AND unsubscribed_at IS NOT NULL)
        ),
    CHECK (subscribed_at <= unsubscribed_at)
);

CREATE UNIQUE INDEX idx_subscriptions_subscriber_id_audience_id ON subscriptions(subscriber_id,audience_id);

CREATE INDEX idx_subscriptions_audience_id_is_active
ON subscriptions(audience_id)
WHERE is_active = TRUE;

-- +goose Down
DROP TABLE IF EXISTS subscriptions;
