-- instance.db baseline (AD-3): the org registry and idempotency results.

CREATE TABLE org_registry (
    org_id     TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'trashed')),
    created_at TEXT NOT NULL
) STRICT;

CREATE TABLE command_results (
    command_id   TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    result       TEXT NOT NULL,
    inverse      TEXT,
    created_at   TEXT NOT NULL
) STRICT;

CREATE INDEX command_results_created_at ON command_results (created_at);
