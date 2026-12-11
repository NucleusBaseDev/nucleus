-- Project labels (FR-45, BEN-38): a name, unique in the project case
-- ignored (checked by the command), and one of eight DESIGN.md colours.
-- Labels on issues come with BEN-41.
CREATE TABLE label (
    org_id     TEXT NOT NULL REFERENCES org (org_id),
    label_id   TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project (project_id),
    name       TEXT NOT NULL,
    color      TEXT NOT NULL CHECK (color IN ('jade', 'amber', 'violet', 'sky', 'rose', 'moss', 'slate', 'red')),
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX label_project ON label (project_id, name);

-- Activity about a project (its statuses, types and labels; BEN-24, BEN-38)
-- and, with the container trash, about a workspace. SQLite cannot widen a
-- CHECK in place: the table is rebuilt with the same rows.
CREATE TABLE activity_new (
    org_id         TEXT NOT NULL REFERENCES org (org_id),
    activity_id    TEXT PRIMARY KEY,
    command_id     TEXT NOT NULL,
    command        TEXT NOT NULL,
    workspace_id   TEXT NOT NULL,
    actor_id       TEXT NOT NULL,
    actor_label    TEXT NOT NULL,
    actor_kind     TEXT NOT NULL CHECK (actor_kind IN ('user', 'agent')),
    client         TEXT NOT NULL DEFAULT '',
    action         TEXT NOT NULL CHECK (action IN ('create', 'update', 'trash')),
    item_kind      TEXT NOT NULL CHECK (item_kind IN ('page', 'folder', 'issue', 'project', 'workspace')),
    item_id        TEXT NOT NULL,
    item_name      TEXT NOT NULL,
    project_id     TEXT,
    folder_id      TEXT,
    changed_fields TEXT NOT NULL DEFAULT '[]',
    version_id     TEXT,
    affected       TEXT NOT NULL DEFAULT '[]',
    tab_id         TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
) STRICT;

INSERT INTO activity_new SELECT * FROM activity;
DROP TABLE activity;
ALTER TABLE activity_new RENAME TO activity;
CREATE INDEX activity_feed ON activity (workspace_id, updated_at DESC, activity_id DESC);
CREATE INDEX activity_open ON activity (item_id, tab_id, actor_id, command, updated_at);
