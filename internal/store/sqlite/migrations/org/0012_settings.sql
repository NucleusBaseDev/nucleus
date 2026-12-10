-- Organization, workspace and project cascading settings (AD-6, BEN-30).
-- scope_id is the org, workspace or project id.
CREATE TABLE setting (
    org_id     TEXT NOT NULL REFERENCES org (org_id),
    level      TEXT NOT NULL CHECK (level IN ('org', 'workspace', 'project')),
    scope_id   TEXT NOT NULL,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    locked     INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0, 1)),
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (level, scope_id, key)
) STRICT;

-- kb_enabled is now a cascade key, off by default (FR-14). Every workspace
-- whose KB is enabled today keeps it with an explicit "on" (owner decision,
-- 2026-12-10). workspace.kb_enabled stays as the effective value, written
-- only by the settings store.
INSERT INTO setting (org_id, level, scope_id, key, value, updated_by, updated_at)
SELECT org_id, 'workspace', workspace_id, 'kb_enabled', 'true', created_by, created_at
  FROM workspace WHERE kb_enabled = 1;
