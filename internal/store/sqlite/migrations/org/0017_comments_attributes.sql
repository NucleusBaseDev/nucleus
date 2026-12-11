-- Issue comments and custom issue attributes (FR-48, FR-49; BEN-46).
-- Every org-file table carries org_id.

-- A comment on an issue: a canonical document tree, append-only (AD-32):
-- never edited, only trashed as a single-item trash unit (AD-28). The
-- author's label and client are kept as written, like activity's.
CREATE TABLE comment (
    org_id        TEXT NOT NULL REFERENCES org (org_id),
    comment_id    TEXT PRIMARY KEY,
    issue_id      TEXT NOT NULL REFERENCES issue (issue_id),
    body          TEXT NOT NULL,
    created_by    TEXT NOT NULL,
    actor_label   TEXT NOT NULL,
    actor_kind    TEXT NOT NULL CHECK (actor_kind IN ('user', 'agent')),
    client        TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    trash_unit_id TEXT
) STRICT;

CREATE INDEX comment_issue ON comment (issue_id, created_at, comment_id);

-- A custom attribute's definition, at the org level (scope_id the org id) or
-- a workspace's (scope_id the workspace id). It applies to every project
-- under its scope. options is a JSON array of names, for select only.
CREATE TABLE attribute_def (
    org_id     TEXT NOT NULL REFERENCES org (org_id),
    attr_id    TEXT PRIMARY KEY,
    level      TEXT NOT NULL CHECK (level IN ('org', 'workspace')),
    scope_id   TEXT NOT NULL,
    name       TEXT NOT NULL,
    type       TEXT NOT NULL CHECK (type IN ('text', 'number', 'select', 'date', 'user')),
    options    TEXT NOT NULL DEFAULT '[]',
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX attribute_def_scope ON attribute_def (level, scope_id);

-- An issue's value of a custom attribute, as JSON (a string, or a number
-- for number attributes; a user attribute holds the user id). Deleting the
-- definition deletes its values.
CREATE TABLE issue_attr (
    org_id   TEXT NOT NULL REFERENCES org (org_id),
    issue_id TEXT NOT NULL REFERENCES issue (issue_id),
    attr_id  TEXT NOT NULL REFERENCES attribute_def (attr_id),
    value    TEXT NOT NULL,
    PRIMARY KEY (issue_id, attr_id)
) STRICT;

CREATE INDEX issue_attr_attr ON issue_attr (attr_id);

-- An issue's timeline reads its activity oldest first.
CREATE INDEX activity_item ON activity (item_id, created_at, activity_id);

-- A trashed comment is a trash unit of its own. SQLite cannot widen a CHECK
-- in place: trash_unit is rebuilt with the same rows (as 0014 did).
CREATE TABLE trash_unit_new (
    org_id             TEXT NOT NULL REFERENCES org (org_id),
    trash_unit_id      TEXT PRIMARY KEY,
    root_kind          TEXT NOT NULL CHECK (root_kind IN ('page', 'folder', 'issue', 'project', 'workspace', 'comment')),
    root_id            TEXT NOT NULL,
    original_parent_id TEXT,
    trashed_by         TEXT NOT NULL,
    actor_label        TEXT NOT NULL,
    client             TEXT NOT NULL DEFAULT '',
    created_at         TEXT NOT NULL
) STRICT;

INSERT INTO trash_unit_new SELECT org_id, trash_unit_id, root_kind, root_id, original_parent_id, trashed_by,
    actor_label, client, created_at FROM trash_unit;
DROP TABLE trash_unit;
ALTER TABLE trash_unit_new RENAME TO trash_unit;

CREATE INDEX trash_unit_root ON trash_unit (root_kind, root_id);
