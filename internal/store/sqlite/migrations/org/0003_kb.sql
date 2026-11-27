-- KB folders and pages (story 6, CAP-7, CAP-16). Folders exist since 0002
-- (Home); they gain their workspace, a case-folded name for the sibling
-- uniqueness rule, and updated_at. Every org-file table carries org_id.

ALTER TABLE folder ADD COLUMN workspace_id TEXT NOT NULL DEFAULT '';
ALTER TABLE folder ADD COLUMN name_fold TEXT NOT NULL DEFAULT '';
ALTER TABLE folder ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';

-- name_fold is computed in Go only (kb.FoldName): the migration's Go step
-- fills it right after this script; the folder id keeps the index valid
-- until then.
UPDATE folder
   SET workspace_id = COALESCE((SELECT k.workspace_id FROM kb k WHERE k.kb_id = folder.kb_id), ''),
       name_fold = folder_id,
       updated_at = created_at;

-- Names are unique, ignoring case, among sibling folders (Home has none).
CREATE UNIQUE INDEX folder_sibling_name ON folder (parent_id, name_fold)
    WHERE parent_id IS NOT NULL AND trash_unit_id IS NULL;
CREATE INDEX folder_workspace ON folder (workspace_id);

-- A page's content is a canonical internal/doc tree (AD-7) as JSON.
-- revision counts every write, content_revision only tree writes (AD-10).
CREATE TABLE page (
    org_id           TEXT NOT NULL REFERENCES org (org_id),
    page_id          TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL REFERENCES workspace (workspace_id),
    folder_id        TEXT NOT NULL REFERENCES folder (folder_id),
    name             TEXT NOT NULL,
    name_fold        TEXT NOT NULL,
    revision         INTEGER NOT NULL DEFAULT 0,
    content_revision INTEGER NOT NULL DEFAULT 0,
    content          TEXT NOT NULL,
    trash_unit_id    TEXT,
    created_by       TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
) STRICT;

-- Names are unique, ignoring case, among the pages of one folder.
CREATE UNIQUE INDEX page_folder_name ON page (folder_id, name_fold) WHERE trash_unit_id IS NULL;
CREATE INDEX page_workspace_updated ON page (workspace_id, updated_at);
