-- The v1 schema of instance.db (AD-3): the organizations and the people who
-- use them. It replaces versions 1 to 14, so its result must stay exactly
-- what they made: a database already at 14 skips it. Never change it once
-- production has run it; add a script.
--
-- Times are fixed-width UTC text (YYYY-MM-DDTHH:MM:SS.nnnnnnnnnZ), so text
-- order is time order.

-- Organizations -----------------------------------------------------------

-- Names are unique ignoring case; name_fold is the lowercased name. The
-- trashed_ columns say who moved an organization to the instance trash and
-- when (FR-20, AD-28); its file moves to data/trash/orgs/ after the commit.
CREATE TABLE org_registry (
    org_id        TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'trashed')),
    created_at    TEXT NOT NULL,
    name_fold     TEXT,
    created_by    TEXT,
    trashed_by    TEXT,
    trashed_label TEXT,
    trashed_at    TEXT
) STRICT;

CREATE UNIQUE INDEX org_registry_name_fold ON org_registry (name_fold);

-- Idempotency results of the commands that write this file.
CREATE TABLE command_results (
    command_id   TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    result       TEXT NOT NULL,
    inverse      TEXT,
    created_at   TEXT NOT NULL
) STRICT;

CREATE INDEX command_results_created_at ON command_results (created_at);

-- Accounts ----------------------------------------------------------------

-- Users are never hard-deleted (AD-19).
CREATE TABLE users (
    user_id        TEXT PRIMARY KEY,
    username       TEXT NOT NULL,
    -- Lowercased username: sign-in and uniqueness ignore case.
    username_fold  TEXT NOT NULL UNIQUE,
    -- argon2id PHC string; NULL until a password is set.
    password_hash  TEXT,
    is_root        INTEGER NOT NULL DEFAULT 0 CHECK (is_root IN (0, 1)),
    deactivated_at TEXT,
    created_at     TEXT NOT NULL,
    -- The account that created this one (FR-8): a non-root admin's users list
    -- shows the accounts they created. NULL for root and the oldest accounts.
    created_by     TEXT,
    -- The create-organization permission (FR-11): root grants and revokes it;
    -- root itself always holds it, whatever this column says.
    can_create_org INTEGER NOT NULL DEFAULT 0 CHECK (can_create_org IN (0, 1))
) STRICT;

-- Root has no password yet: `serve` sets it from NUCLEUS_ROOT_PASSWORD or
-- the setup token.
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

-- Browsers that have signed in as a user (AD-33, NFR-9): each has its own
-- sign-in limit for that user, so failures elsewhere can't lock it out. Only
-- the SHA-256 of the 256-bit cookie value is stored. A browser several users
-- sign in from has a value, and a row, for each.
CREATE TABLE user_browsers (
    browser_hash    TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users (user_id),
    created_at      TEXT NOT NULL,
    last_sign_in_at TEXT NOT NULL
) STRICT;

-- For forgetting a user's expired, oldest or other browsers.
CREATE INDEX user_browsers_user ON user_browsers (user_id, last_sign_in_at);

-- Access tokens (AD-3, AD-33, NFR-8). Only the SHA-256 of a token is stored;
-- prefix_hint is the 8 characters after "nuc_", shown so a user can tell
-- tokens apart. Revoked tokens are kept and listed.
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

CREATE TABLE user_settings (
    user_id TEXT NOT NULL REFERENCES users(user_id),
    key TEXT NOT NULL,
    value INTEGER NOT NULL CHECK (value IN (0, 1)),
    PRIMARY KEY (user_id, key)
) STRICT;

CREATE TABLE user_time_zone (
    user_id TEXT PRIMARY KEY REFERENCES users(user_id),
    time_zone TEXT NOT NULL
) STRICT;

-- Permissions -------------------------------------------------------------

-- Grants (AD-3, AD-4, FR-10): one role per user on one organization,
-- workspace, project or KB. A grant covers everything inside its resource;
-- grants only add access. Grants on a resource that is gone are ignored by
-- access, so no cross-file foreign key is needed.
CREATE TABLE grants (
    user_id       TEXT NOT NULL REFERENCES users (user_id),
    org_id        TEXT NOT NULL,
    resource_kind TEXT NOT NULL CHECK (resource_kind IN ('org', 'workspace', 'project', 'kb')),
    resource_id   TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'editor', 'read_only')),
    granted_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    PRIMARY KEY (user_id, resource_kind, resource_id)
) STRICT;

CREATE INDEX grants_resource ON grants (org_id, resource_kind, resource_id);

-- Root's entries into organizations (FR-12, AD-5): one row per credential
-- (a session or a token), organization and UTC day, so the daily audit entry
-- is written once. Rows of earlier days are pruned as new ones are written.
CREATE TABLE root_access_days (
    credential TEXT NOT NULL,
    org_id     TEXT NOT NULL,
    day        TEXT NOT NULL,
    PRIMARY KEY (credential, org_id, day)
) STRICT;

-- The audit log (FR-71). Details never hold passwords, tokens or session ids.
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

-- Instance ----------------------------------------------------------------

-- Instance-level cascading settings (AD-6). Organization, workspace and
-- project rows live in each org file. Only `settings` resolves them.
CREATE TABLE setting (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    locked     INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0, 1)),
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
) STRICT;

CREATE TABLE theme_asset (
    id           TEXT PRIMARY KEY,
    org_id       TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    project_id   TEXT NOT NULL,
    content_type TEXT NOT NULL,
    content      BLOB NOT NULL
) STRICT;

CREATE INDEX theme_asset_org ON theme_asset(org_id);

-- Instance invalidations carry no command payload, session id or credentials.
CREATE TABLE live_event (
    sequence INTEGER PRIMARY KEY AUTOINCREMENT,
    event TEXT NOT NULL
) STRICT;

-- The data epoch (AD-21). This script's Go step seeds a UUIDv7 on first
-- open. Only restore rotates it.
CREATE TABLE data_epoch (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    epoch TEXT NOT NULL,
    restored_at TEXT
) STRICT;
