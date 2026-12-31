-- Who is working on an issue, at most one holder at a time. A row goes when
-- the holder or a person releases the issue, or when it moves to a done
-- status. A Go step (claims_migration.go) fills the table from the texts of
-- the workspace attribute "Claimed by", which stay as they are.
CREATE TABLE issue_claim (
    org_id        TEXT NOT NULL REFERENCES org (org_id),
    issue_id      TEXT PRIMARY KEY REFERENCES issue (issue_id),
    -- The holder: a user, or an agent acting as one. user_id is '' for a claim
    -- made from an old text, which doesn't say whose agent wrote it.
    user_id       TEXT NOT NULL,
    user_name     TEXT NOT NULL,
    actor_kind    TEXT NOT NULL CHECK (actor_kind IN ('user', 'agent')),
    client        TEXT NOT NULL DEFAULT '',
    -- The identifier an agent gave itself, '' for none: a label, not proof.
    agent         TEXT NOT NULL DEFAULT '',
    -- Where the work is done, such as a branch; '' when not said.
    place         TEXT NOT NULL DEFAULT '',
    claimed_at    TEXT NOT NULL,
    -- The holder's last write to the issue; the claim is quiet 12 hours later.
    last_write_at TEXT NOT NULL
) STRICT;
