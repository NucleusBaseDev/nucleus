-- Workspace activity (BEN-25, AD-32) and trash units (BEN-26, AD-28).
-- Every org-file table carries org_id.

-- One row per org command that changed a page, folder or issue. Autosaves
-- by one (item, tab) within 10 minutes update the open row: created_at is
-- the first write, updated_at the last, and the feed is ordered by
-- updated_at, so the window rolls with the edits: an unbroken editing
-- session stays one row. Activity is never pruned; version_id may name a version that
-- was (the entry reads as expired).
CREATE TABLE activity (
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
    item_kind      TEXT NOT NULL CHECK (item_kind IN ('page', 'folder', 'issue')),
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

CREATE INDEX activity_feed ON activity (workspace_id, updated_at DESC, activity_id DESC);
CREATE INDEX activity_open ON activity (item_id, tab_id, actor_id, command, updated_at);

-- One trash action: the root item and every descendant stamped with
-- trash_unit_id in the same transaction.
CREATE TABLE trash_unit (
    org_id             TEXT NOT NULL REFERENCES org (org_id),
    trash_unit_id      TEXT PRIMARY KEY,
    root_kind          TEXT NOT NULL CHECK (root_kind IN ('page', 'folder', 'issue')),
    root_id            TEXT NOT NULL,
    original_parent_id TEXT,
    trashed_by         TEXT NOT NULL,
    actor_label        TEXT NOT NULL,
    client             TEXT NOT NULL DEFAULT '',
    created_at         TEXT NOT NULL
) STRICT;
