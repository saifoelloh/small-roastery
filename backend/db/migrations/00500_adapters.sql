-- +goose Up
CREATE TABLE notification_outbox (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind       text        NOT NULL CHECK (char_length(kind) BETWEEN 1 AND 40),
    ref        text        NOT NULL CHECK (char_length(ref) <= 60),
    recipient  text        NOT NULL DEFAULT '' CHECK (char_length(recipient) <= 254),
    subject    text        NOT NULL DEFAULT '' CHECK (char_length(subject) <= 300),
    body_text  text        NOT NULL DEFAULT '' CHECK (char_length(body_text) <= 20000),
    body_html  text        NOT NULL DEFAULT '' CHECK (char_length(body_html) <= 100000),
    status     text        NOT NULL CHECK (status IN ('SENT', 'FAILED')),
    attempts   integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    error      text        NOT NULL DEFAULT '' CHECK (char_length(error) <= 200),
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz,
    CHECK ((status = 'SENT') = (sent_at IS NOT NULL))
);
CREATE INDEX notification_outbox_status_idx ON notification_outbox (status, id DESC);

CREATE TABLE shipping_rate_cache (
    key        text        PRIMARY KEY CHECK (char_length(key) BETWEEN 1 AND 200),
    payload    jsonb       NOT NULL CHECK (jsonb_typeof(payload) = 'array' AND pg_column_size(payload) <= 262144),
    expires_at timestamptz NOT NULL
);
CREATE INDEX shipping_rate_cache_expires_idx ON shipping_rate_cache (expires_at);

-- +goose Down
DROP TABLE shipping_rate_cache;
DROP TABLE notification_outbox;
