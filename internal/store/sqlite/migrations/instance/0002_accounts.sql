-- Accounts, sessions and the audit log (story 5, AD-3, AD-33, AD-30).

-- Users are never hard-deleted (AD-19). Root is created here with no
-- password; `serve` sets it from NUCLEUS_ROOT_PASSWORD or the setup token.
CREATE TABLE users (
    user_id        TEXT PRIMARY KEY,
    username       TEXT NOT NULL,
    -- Lowercased username: sign-in and uniqueness ignore case.
    username_fold  TEXT NOT NULL UNIQUE,
    -- argon2id PHC string; NULL until a password is set.
    password_hash  TEXT,
    is_root        INTEGER NOT NULL DEFAULT 0 CHECK (is_root IN (0, 1)),
    deactivated_at TEXT,
    created_at     TEXT NOT NULL
) STRICT;

INSERT INTO users (user_id, username, username_fold, password_hash, is_root, created_at)
VALUES ('00000000-0000-7000-8000-000000000001', 'root', 'root', NULL, 1, strftime('%Y-%m-%dT%H:%M:%S', 'now') || '.000000000Z');

-- Server-side sessions. Only the SHA-256 of the 256-bit session id is stored.
CREATE TABLE sessions (
    session_hash TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (user_id),
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL
) STRICT;

CREATE INDEX sessions_user ON sessions (user_id);

-- Times are fixed-width UTC text (YYYY-MM-DDTHH:MM:SS.nnnnnnnnnZ) so text order is time order.

-- FR-71 audit log. Details never hold passwords, tokens or session ids.
CREATE TABLE audit_log (
    audit_id    INTEGER PRIMARY KEY AUTOINCREMENT,
    at          TEXT NOT NULL,
    kind        TEXT NOT NULL,
    command_id  TEXT NOT NULL,
    actor_id    TEXT NOT NULL,
    actor_kind  TEXT NOT NULL,
    target_kind TEXT NOT NULL,
    target_id   TEXT NOT NULL,
    details     TEXT
) STRICT;

CREATE INDEX audit_log_at ON audit_log (at);

-- Org names are unique ignoring case; name_fold is the lowercased name.
ALTER TABLE org_registry ADD COLUMN name_fold TEXT;
ALTER TABLE org_registry ADD COLUMN created_by TEXT;
CREATE UNIQUE INDEX org_registry_name_fold ON org_registry (name_fold);
