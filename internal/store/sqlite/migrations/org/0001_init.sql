-- orgs/<org_id>.db baseline (AD-3): idempotency results. Every org-file
-- table carries org_id.

CREATE TABLE command_results (
    org_id       TEXT NOT NULL,
    command_id   TEXT NOT NULL,
    name         TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    result       TEXT NOT NULL,
    inverse      TEXT,
    created_at   TEXT NOT NULL,
    PRIMARY KEY (org_id, command_id)
) STRICT;

CREATE INDEX command_results_created_at ON command_results (created_at);
