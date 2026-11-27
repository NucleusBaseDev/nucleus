-- The organization row, its workspaces, their knowledge bases and folders
-- (story 5, AD-3). Every org-file table carries org_id.

CREATE TABLE org (
    org_id     TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    -- FR-6: "Just me" (solo) or "A team" (team); NULL until chosen.
    mode       TEXT CHECK (mode IN ('solo', 'team')),
    revision   INTEGER NOT NULL DEFAULT 1,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE TABLE workspace (
    org_id        TEXT NOT NULL REFERENCES org (org_id),
    workspace_id  TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    kb_enabled    INTEGER NOT NULL DEFAULT 1 CHECK (kb_enabled IN (0, 1)),
    revision      INTEGER NOT NULL DEFAULT 1,
    trash_unit_id TEXT,
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL
) STRICT;

CREATE TABLE kb (
    org_id       TEXT NOT NULL REFERENCES org (org_id),
    kb_id        TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL UNIQUE REFERENCES workspace (workspace_id),
    created_at   TEXT NOT NULL
) STRICT;

-- Folders descend from the KB, rooted at Home (parent_id NULL, is_home 1).
CREATE TABLE folder (
    org_id        TEXT NOT NULL REFERENCES org (org_id),
    folder_id     TEXT PRIMARY KEY,
    kb_id         TEXT NOT NULL REFERENCES kb (kb_id),
    parent_id     TEXT REFERENCES folder (folder_id),
    name          TEXT NOT NULL,
    purpose       TEXT,
    is_home       INTEGER NOT NULL DEFAULT 0 CHECK (is_home IN (0, 1)),
    revision      INTEGER NOT NULL DEFAULT 1,
    trash_unit_id TEXT,
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX folder_one_home ON folder (kb_id) WHERE is_home = 1;
