-- Projects, their statuses and issue types, and issues (story 7, CAP-10,
-- CAP-11 basics). Every org-file table carries org_id.

-- key_prefix is unique in the org (trashed projects included) and never
-- changes; next_number only grows, so an issue number is never reused
-- (AD-13).
CREATE TABLE project (
    org_id        TEXT NOT NULL REFERENCES org (org_id),
    project_id    TEXT PRIMARY KEY,
    workspace_id  TEXT NOT NULL REFERENCES workspace (workspace_id),
    name          TEXT NOT NULL,
    key_prefix    TEXT NOT NULL,
    next_number   INTEGER NOT NULL DEFAULT 1 CHECK (next_number >= 1),
    revision      INTEGER NOT NULL DEFAULT 0,
    trash_unit_id TEXT,
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX project_prefix ON project (org_id, key_prefix);
CREATE INDEX project_workspace ON project (workspace_id, created_at, project_id);

CREATE TABLE status (
    org_id     TEXT NOT NULL REFERENCES org (org_id),
    status_id  TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project (project_id),
    name       TEXT NOT NULL,
    category   TEXT NOT NULL CHECK (category IN ('backlog', 'unstarted', 'started', 'done')),
    rank       TEXT NOT NULL,
    UNIQUE (project_id, status_id)
) STRICT;

CREATE INDEX status_project ON status (project_id, rank);

CREATE TABLE issue_type (
    org_id     TEXT NOT NULL REFERENCES org (org_id),
    type_id    TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project (project_id),
    name       TEXT NOT NULL,
    rank       TEXT NOT NULL,
    UNIQUE (project_id, type_id)
) STRICT;

CREATE INDEX issue_type_project ON issue_type (project_id, rank);

-- description is a canonical internal/doc tree (AD-7) as JSON. revision
-- counts every write, content_revision only description writes (AD-10).
CREATE TABLE issue (
    org_id            TEXT NOT NULL REFERENCES org (org_id),
    issue_id          TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL REFERENCES project (project_id),
    number            INTEGER NOT NULL CHECK (number >= 1),
    title             TEXT NOT NULL,
    description       TEXT NOT NULL,
    status_id         TEXT NOT NULL,
    type_id           TEXT NOT NULL,
    priority          TEXT NOT NULL DEFAULT 'none' CHECK (priority IN ('none', 'urgent', 'high', 'medium', 'low')),
    revision          INTEGER NOT NULL DEFAULT 0,
    content_revision  INTEGER NOT NULL DEFAULT 0,
    status_changed_at TEXT,
    done_at           TEXT,
    trash_unit_id     TEXT,
    created_by        TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    -- An issue's status and type belong to its own project.
    FOREIGN KEY (project_id, status_id) REFERENCES status (project_id, status_id),
    FOREIGN KEY (project_id, type_id) REFERENCES issue_type (project_id, type_id)
) STRICT;

-- The key PREFIX-N: one number per project, trashed issues included.
CREATE UNIQUE INDEX issue_project_number ON issue (project_id, number);
