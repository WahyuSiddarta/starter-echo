-- Idempotency locks and stored responses, used when REDIS_URL is not set.
-- A row is locked while locked_until is in the future. response holds the
-- stored response once the request finishes, until expires_at. PostgreSQL has
-- no TTL, so reads start a background job, at most once a minute per
-- instance, that deletes expired rows.
CREATE TABLE idempotency_keys (
    key text PRIMARY KEY,
    token uuid NOT NULL,
    response bytea,
    locked_until timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX idempotency_keys_expires_at ON idempotency_keys (expires_at);
