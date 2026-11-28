-- Access tokens (story 10, AD-3, AD-33, NFR-8). Only the SHA-256 of a token
-- is stored; prefix_hint is the 8 characters after "nuc_", shown so a user
-- can tell tokens apart. Revoked tokens are kept and listed.
CREATE TABLE access_token (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (user_id),
    name         TEXT NOT NULL,
    -- Folded name: active names are unique per user, ignoring case.
    name_fold    TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    prefix_hint  TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at   TEXT
) STRICT;

CREATE UNIQUE INDEX access_token_active_name ON access_token (user_id, name_fold) WHERE revoked_at IS NULL;
CREATE INDEX access_token_user ON access_token (user_id, created_at, id);
