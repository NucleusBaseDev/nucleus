-- Container trash (FR-20, FR-21, BEN-39, AD-28): a project or a workspace
-- is a trash unit of its own. Only the container row is stamped; what it
-- holds is hidden through the joins on its trash_unit_id. SQLite cannot
-- widen a CHECK in place: trash_unit is rebuilt with the same rows.
CREATE TABLE trash_unit_new (
    org_id             TEXT NOT NULL REFERENCES org (org_id),
    trash_unit_id      TEXT PRIMARY KEY,
    root_kind          TEXT NOT NULL CHECK (root_kind IN ('page', 'folder', 'issue', 'project', 'workspace')),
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

-- The linked-page index reads a project's trash state: a project trashed,
-- restored or deleted changes what it lists.
CREATE TRIGGER linked_page_project_update AFTER UPDATE OF trash_unit_id ON project BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_project_delete AFTER DELETE ON project BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
