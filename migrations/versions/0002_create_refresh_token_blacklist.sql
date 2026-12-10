-- Revoked refresh tokens, maintained by hand: the app only reads this table,
-- and only when REDIS_URL is not set. Refresh tokens themselves are signed and
-- not stored.
--
-- id is either a refresh token's ID (its jti claim), which revokes that login,
-- or a user_id, which revokes that user's refresh tokens issued before
-- revoked_before. Logins after revoked_before keep working.
--
-- A row older than 30 days revokes nothing that has not already expired, and
-- can be deleted.
CREATE TABLE refresh_token_blacklist (
    id uuid PRIMARY KEY,
    revoked_before timestamptz NOT NULL DEFAULT now(),
    note text,
    created_at timestamptz NOT NULL DEFAULT now()
);
