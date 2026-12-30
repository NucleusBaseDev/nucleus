-- The v1 schema of orgs/<org_id>.db (AD-3): one organization's workspaces,
-- knowledge bases, projects and issues. It replaces versions 1 to 22, so its
-- result must stay exactly what they made: a database already at 22 skips
-- it. Never change it once production has run it; add a script.
--
-- Every table of rows people make carries org_id. Users are ids of
-- instance.db, checked by the commands: no foreign key crosses files.

-- Idempotency results of the commands that write this file.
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

-- Organization and workspaces ---------------------------------------------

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
    -- The effective value of the kb_enabled setting (FR-14), written only by
    -- the settings store.
    kb_enabled    INTEGER NOT NULL DEFAULT 1 CHECK (kb_enabled IN (0, 1)),
    revision      INTEGER NOT NULL DEFAULT 1,
    trash_unit_id TEXT,
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL
) STRICT;

-- Organization, workspace and project cascading settings (AD-6). scope_id is
-- the org, workspace or project id.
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

-- Knowledge base ----------------------------------------------------------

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
    created_at    TEXT NOT NULL,
    workspace_id  TEXT NOT NULL DEFAULT '',
    -- Computed in Go only (kb.FoldName), for pages too.
    name_fold     TEXT NOT NULL DEFAULT '',
    updated_at    TEXT NOT NULL DEFAULT '',
    -- The AI and Non-AI tags (CAP-9): a folder's tag applies beneath it, and
    -- the nearest tag up the folder chain wins. NULL is no tag of its own.
    tag           TEXT CHECK (tag IN ('ai', 'non_ai'))
) STRICT;

CREATE UNIQUE INDEX folder_one_home ON folder (kb_id) WHERE is_home = 1;
CREATE INDEX folder_workspace ON folder (workspace_id);
-- Names are unique, ignoring case, among sibling folders (Home has none).
CREATE UNIQUE INDEX folder_sibling_name ON folder (parent_id, name_fold)
    WHERE parent_id IS NOT NULL AND trash_unit_id IS NULL;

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
    updated_at       TEXT NOT NULL,
    tag              TEXT CHECK (tag IN ('ai', 'non_ai')),
    -- A template is offered when a new page is created in its workspace
    -- (FR-36); the new page copies its tree with fresh block ids.
    is_template      INTEGER NOT NULL DEFAULT 0 CHECK (is_template IN (0, 1))
) STRICT;

CREATE INDEX page_workspace_updated ON page (workspace_id, updated_at);
-- Names are unique, ignoring case, among the pages of one folder.
CREATE UNIQUE INDEX page_folder_name ON page (folder_id, name_fold) WHERE trash_unit_id IS NULL;

-- Projects ----------------------------------------------------------------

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

-- Project labels (FR-45): a name, unique in the project case ignored
-- (checked by the command), and one of eight DESIGN.md colours.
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

-- Issues ------------------------------------------------------------------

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
    -- A user id: the command checks membership.
    assignee_id       TEXT,
    -- A calendar date, YYYY-MM-DD, with no time and no zone.
    due_date          TEXT CHECK (due_date IS NULL OR length(due_date) = 10),
    -- Another issue of the project; issues.SetParent refuses cycles.
    parent_id         TEXT,
    -- The order people give a project's issues by hand (AD-12): a fractional
    -- index, compared as text. internal/issues/rank.go says how a rank is
    -- made; every insert gives one.
    rank              TEXT NOT NULL DEFAULT '',
    -- An issue's status and type belong to its own project.
    FOREIGN KEY (project_id, status_id) REFERENCES status (project_id, status_id),
    FOREIGN KEY (project_id, type_id) REFERENCES issue_type (project_id, type_id)
) STRICT;

-- The key PREFIX-N: one number per project, trashed issues included.
CREATE UNIQUE INDEX issue_project_number ON issue (project_id, number);
CREATE INDEX issue_parent ON issue (parent_id);
-- The list sorted by hand, and the neighbours of a place in it.
CREATE INDEX issue_project_rank ON issue (project_id, rank, number DESC);

-- The labels an issue carries, each one of its project's labels. Deleting a
-- label deletes its rows here (FR-45).
CREATE TABLE issue_label (
    org_id   TEXT NOT NULL REFERENCES org (org_id),
    issue_id TEXT NOT NULL REFERENCES issue (issue_id),
    label_id TEXT NOT NULL REFERENCES label (label_id),
    PRIMARY KEY (issue_id, label_id)
) STRICT;

CREATE INDEX issue_label_label ON issue_label (label_id);

-- A comment on an issue (FR-48): a canonical document tree, append-only
-- (AD-32): never edited, only trashed as a single-item trash unit (AD-28).
-- The author's label and client are kept as written, like activity's.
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

-- A custom attribute's definition (FR-49), at the org level (scope_id the
-- org id) or a workspace's (scope_id the workspace id). It applies to every
-- project under its scope. options is a JSON array of names, for select only.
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

-- Versions, activity and trash --------------------------------------------

-- Versions of pages and issues (AD-11): full snapshots of the tree and
-- attributes, gzip-compressed JSON. Numbers are per item, only grow and are
-- never reused (version_item.next_number).
CREATE TABLE version (
    org_id           TEXT NOT NULL REFERENCES org (org_id),
    version_id       TEXT PRIMARY KEY,
    item_kind        TEXT NOT NULL CHECK (item_kind IN ('page', 'issue')),
    item_id          TEXT NOT NULL,
    number           INTEGER NOT NULL CHECK (number >= 1),
    kind             TEXT NOT NULL CHECK (kind IN ('save', 'agent', 'pre_write', 'kept_unsaved', 'restore')),
    author_id        TEXT NOT NULL,
    author_label     TEXT NOT NULL,
    client           TEXT NOT NULL DEFAULT '',
    revision         INTEGER NOT NULL,
    content_revision INTEGER NOT NULL,
    snapshot         BLOB NOT NULL,
    created_at       TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX version_item_number ON version (item_kind, item_id, number);
CREATE INDEX version_created_at ON version (created_at);

-- Per item: the next version number and the last writer (the author of a
-- pre_write version).
CREATE TABLE version_item (
    org_id       TEXT NOT NULL REFERENCES org (org_id),
    item_kind    TEXT NOT NULL CHECK (item_kind IN ('page', 'issue')),
    item_id      TEXT NOT NULL,
    next_number  INTEGER NOT NULL DEFAULT 1 CHECK (next_number >= 1),
    writer_id    TEXT,
    writer_label TEXT,
    PRIMARY KEY (item_kind, item_id)
) STRICT;

-- Workspace activity (AD-32): one row per org command that changed a page,
-- folder, issue, project or workspace. Autosaves by one (item, tab) within
-- 10 minutes update the open row: created_at is the first write, updated_at
-- the last, and the feed is ordered by updated_at, so the window rolls with
-- the edits: an unbroken editing session stays one row. Activity is never
-- pruned; version_id may name a version that was (the entry reads as
-- expired).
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

CREATE INDEX activity_feed ON activity (workspace_id, updated_at DESC, activity_id DESC);
CREATE INDEX activity_open ON activity (item_id, tab_id, actor_id, command, updated_at);
-- An issue's timeline reads its activity oldest first.
CREATE INDEX activity_item ON activity (item_id, created_at, activity_id);

-- One trash action (AD-28). The root item and every descendant are stamped
-- with trash_unit_id in the same transaction. A project or a workspace is a
-- unit of its own: only its row is stamped, and what it holds is hidden
-- through the joins on that. A comment is a unit of its own too.
CREATE TABLE trash_unit (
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

CREATE INDEX trash_unit_root ON trash_unit (root_kind, root_id);

-- Files -------------------------------------------------------------------

-- Uploaded files (FR-25..FR-27, AD-20): one row per upload, owned by the
-- page or issue it was uploaded into. The bytes live once per content in
-- data/orgs/<org_id>/files/<sha256>, shared by every row with that sha256; a
-- blob is deleted only when no row names it. unreferenced_since is set by
-- the cleanup job when no current content, retained version, comment or trash
-- unit references the file, and cleared when one does again; a row
-- unreferenced for 24 h is deleted.
CREATE TABLE file (
    org_id             TEXT NOT NULL REFERENCES org (org_id),
    file_id            TEXT PRIMARY KEY,
    sha256             TEXT NOT NULL,
    name               TEXT NOT NULL,
    content_type       TEXT NOT NULL,
    size               INTEGER NOT NULL CHECK (size >= 0),
    item_kind          TEXT NOT NULL CHECK (item_kind IN ('page', 'issue')),
    item_id            TEXT NOT NULL,
    created_by         TEXT NOT NULL,
    created_at         TEXT NOT NULL,
    unreferenced_since TEXT
) STRICT;

CREATE INDEX file_sha256 ON file (sha256);
CREATE INDEX file_item ON file (item_kind, item_id);

-- Links -------------------------------------------------------------------

-- The one link table, owned by internal/links (AD-29, CAP-8). Content links
-- are derived from the inline references of page content and issue
-- descriptions, keyed by source item and block; explicit links are made by
-- link commands. Every reference is an id, so renames and moves break
-- nothing.
CREATE TABLE link (
    org_id          TEXT NOT NULL REFERENCES org (org_id),
    link_id         TEXT PRIMARY KEY,
    origin          TEXT NOT NULL CHECK (origin IN ('content', 'explicit')),
    source_kind     TEXT NOT NULL CHECK (source_kind IN ('page', 'issue')),
    source_id       TEXT NOT NULL,
    source_block_id TEXT,
    target_kind     TEXT NOT NULL CHECK (target_kind IN ('page', 'issue')),
    target_id       TEXT NOT NULL,
    -- The heading block of a section link.
    target_block_id TEXT,
    created_by      TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    -- Set on typed issue -> issue links only (FR-43): origin explicit, stored
    -- once in canonical direction (relates ordered by lower id).
    link_type       TEXT CHECK (link_type IS NULL OR link_type IN ('blocks', 'duplicates', 'relates'))
) STRICT;

CREATE INDEX link_target ON link (target_kind, target_id, created_at);
CREATE INDEX link_source ON link (source_kind, source_id, created_at);
CREATE INDEX link_page_pair ON link (org_id, source_kind, source_id, target_kind, target_id);
CREATE INDEX link_page_pair_time ON link (org_id, source_kind, source_id, target_kind, target_id, created_at);
CREATE INDEX link_page_pair_explicit ON link (org_id, source_kind, source_id, target_kind, target_id, link_id DESC) WHERE origin = 'explicit';
-- One row per (source, block, target, heading) and type per origin; NULL
-- block ids and types compare equal here.
CREATE UNIQUE INDEX link_unique ON link (
    origin, source_kind, source_id, COALESCE(source_block_id, ''),
    target_kind, target_id, COALESCE(target_block_id, ''), COALESCE(link_type, '')
);

-- Linked pages: one row per issue, page and direction, counted and ordered,
-- kept by the triggers below in the transaction of each link write. The
-- epoch's token changes with every write that can change a list of them.
CREATE TABLE linked_page_epoch (id INTEGER PRIMARY KEY CHECK(id = 1), token BLOB NOT NULL) STRICT;
INSERT INTO linked_page_epoch VALUES (1, randomblob(16));

CREATE TABLE linked_page_group (
    org_id TEXT NOT NULL,
    issue_id TEXT NOT NULL,
    incoming INTEGER NOT NULL,
    page_id TEXT NOT NULL,
    linked_at TEXT NOT NULL,
    content INTEGER NOT NULL,
    explicit INTEGER NOT NULL,
    link_id TEXT NOT NULL,
    content_count INTEGER NOT NULL DEFAULT 0,
    explicit_count INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (org_id, issue_id, incoming, page_id)
) STRICT;

CREATE INDEX linked_page_order ON linked_page_group (org_id, issue_id, incoming, linked_at DESC, page_id DESC);

CREATE TRIGGER linked_page_link_insert AFTER INSERT ON link BEGIN
 INSERT INTO linked_page_group
 SELECT NEW.org_id, CASE WHEN NEW.source_kind = 'issue' THEN NEW.source_id ELSE NEW.target_id END,
 CASE WHEN NEW.source_kind = 'page' THEN 1 ELSE 0 END,
 CASE WHEN NEW.source_kind = 'page' THEN NEW.source_id ELSE NEW.target_id END,
 NEW.created_at, NEW.origin = 'content', NEW.origin = 'explicit',
 CASE WHEN NEW.origin = 'explicit' THEN NEW.link_id ELSE '' END,
 NEW.origin = 'content', NEW.origin = 'explicit' WHERE ((NEW.source_kind = 'issue' AND NEW.target_kind = 'page') OR (NEW.source_kind = 'page' AND NEW.target_kind = 'issue'))
 ON CONFLICT(org_id, issue_id, incoming, page_id) DO UPDATE SET
 linked_at = MIN(linked_at, excluded.linked_at),
 content_count = content_count + excluded.content_count,
 explicit_count = explicit_count + excluded.explicit_count,
 content = (content_count + excluded.content_count > 0),
 explicit = (explicit_count + excluded.explicit_count > 0),
 link_id = MAX(link_id, excluded.link_id);
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;

CREATE TRIGGER linked_page_link_delete AFTER DELETE ON link BEGIN
 DELETE FROM linked_page_group WHERE org_id = OLD.org_id AND issue_id = CASE WHEN OLD.source_kind = 'issue' THEN OLD.source_id ELSE OLD.target_id END AND incoming = CASE WHEN OLD.source_kind = 'page' THEN 1 ELSE 0 END AND page_id = CASE WHEN OLD.source_kind = 'page' THEN OLD.source_id ELSE OLD.target_id END AND ((OLD.source_kind = 'issue' AND OLD.target_kind = 'page') OR (OLD.source_kind = 'page' AND OLD.target_kind = 'issue')) AND content_count + explicit_count = 1;
 UPDATE linked_page_group SET
 content_count = content_count - (OLD.origin = 'content'),
 explicit_count = explicit_count - (OLD.origin = 'explicit'),
 content = (content_count - (OLD.origin = 'content') > 0),
 explicit = (explicit_count - (OLD.origin = 'explicit') > 0),
 linked_at = COALESCE((SELECT created_at FROM link WHERE org_id = OLD.org_id AND source_kind = OLD.source_kind AND source_id = OLD.source_id AND target_kind = OLD.target_kind AND target_id = OLD.target_id ORDER BY created_at LIMIT 1), linked_at),
 link_id = COALESCE((SELECT link_id FROM link WHERE org_id = OLD.org_id AND source_kind = OLD.source_kind AND source_id = OLD.source_id AND target_kind = OLD.target_kind AND target_id = OLD.target_id AND origin = 'explicit' ORDER BY link_id DESC LIMIT 1), '')
 WHERE org_id = OLD.org_id AND issue_id = CASE WHEN OLD.source_kind = 'issue' THEN OLD.source_id ELSE OLD.target_id END AND incoming = CASE WHEN OLD.source_kind = 'page' THEN 1 ELSE 0 END AND page_id = CASE WHEN OLD.source_kind = 'page' THEN OLD.source_id ELSE OLD.target_id END AND ((OLD.source_kind = 'issue' AND OLD.target_kind = 'page') OR (OLD.source_kind = 'page' AND OLD.target_kind = 'issue'));
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;

CREATE TRIGGER linked_page_link_update AFTER UPDATE ON link BEGIN
 DELETE FROM linked_page_group WHERE org_id = OLD.org_id AND issue_id = CASE WHEN OLD.source_kind = 'issue' THEN OLD.source_id ELSE OLD.target_id END AND incoming = CASE WHEN OLD.source_kind = 'page' THEN 1 ELSE 0 END AND page_id = CASE WHEN OLD.source_kind = 'page' THEN OLD.source_id ELSE OLD.target_id END AND ((OLD.source_kind = 'issue' AND OLD.target_kind = 'page') OR (OLD.source_kind = 'page' AND OLD.target_kind = 'issue')) AND content_count + explicit_count = 1;
 UPDATE linked_page_group SET
 content_count = content_count - (OLD.origin = 'content'),
 explicit_count = explicit_count - (OLD.origin = 'explicit'),
 content = (content_count - (OLD.origin = 'content') > 0),
 explicit = (explicit_count - (OLD.origin = 'explicit') > 0),
 linked_at = COALESCE((SELECT created_at FROM link WHERE org_id = OLD.org_id AND source_kind = OLD.source_kind AND source_id = OLD.source_id AND target_kind = OLD.target_kind AND target_id = OLD.target_id ORDER BY created_at LIMIT 1), linked_at),
 link_id = COALESCE((SELECT link_id FROM link WHERE org_id = OLD.org_id AND source_kind = OLD.source_kind AND source_id = OLD.source_id AND target_kind = OLD.target_kind AND target_id = OLD.target_id AND origin = 'explicit' ORDER BY link_id DESC LIMIT 1), '')
 WHERE org_id = OLD.org_id AND issue_id = CASE WHEN OLD.source_kind = 'issue' THEN OLD.source_id ELSE OLD.target_id END AND incoming = CASE WHEN OLD.source_kind = 'page' THEN 1 ELSE 0 END AND page_id = CASE WHEN OLD.source_kind = 'page' THEN OLD.source_id ELSE OLD.target_id END AND ((OLD.source_kind = 'issue' AND OLD.target_kind = 'page') OR (OLD.source_kind = 'page' AND OLD.target_kind = 'issue'));
 INSERT INTO linked_page_group
 SELECT NEW.org_id, CASE WHEN NEW.source_kind = 'issue' THEN NEW.source_id ELSE NEW.target_id END,
 CASE WHEN NEW.source_kind = 'page' THEN 1 ELSE 0 END,
 CASE WHEN NEW.source_kind = 'page' THEN NEW.source_id ELSE NEW.target_id END,
 NEW.created_at, NEW.origin = 'content', NEW.origin = 'explicit',
 CASE WHEN NEW.origin = 'explicit' THEN NEW.link_id ELSE '' END,
 NEW.origin = 'content', NEW.origin = 'explicit' WHERE ((NEW.source_kind = 'issue' AND NEW.target_kind = 'page') OR (NEW.source_kind = 'page' AND NEW.target_kind = 'issue'))
 ON CONFLICT(org_id, issue_id, incoming, page_id) DO UPDATE SET
 linked_at = MIN(linked_at, excluded.linked_at),
 content_count = content_count + excluded.content_count,
 explicit_count = explicit_count + excluded.explicit_count,
 content = (content_count + excluded.content_count > 0),
 explicit = (explicit_count + excluded.explicit_count > 0),
 link_id = MAX(link_id, excluded.link_id);
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;

CREATE TRIGGER linked_page_page_insert AFTER INSERT ON page BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_page_delete AFTER DELETE ON page BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_page_update AFTER UPDATE OF page_id, org_id, workspace_id, trash_unit_id ON page BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_workspace_insert AFTER INSERT ON workspace BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_workspace_delete AFTER DELETE ON workspace BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_workspace_update AFTER UPDATE OF workspace_id, org_id, trash_unit_id, kb_enabled ON workspace BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_project_update AFTER UPDATE OF trash_unit_id ON project BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_project_delete AFTER DELETE ON project BEGIN
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;

-- Search ------------------------------------------------------------------

-- The search index (FR-52, FR-53, AD-24): one row per item title (block_id
-- '') and per text block of its tree, kept by the search module's derived
-- step inside each write. search_fts indexes it as external content; the
-- triggers keep the two in step.
CREATE TABLE search_block (
    id        INTEGER PRIMARY KEY,
    org_id    TEXT NOT NULL REFERENCES org (org_id),
    item_kind TEXT NOT NULL CHECK (item_kind IN ('page', 'issue')),
    item_id   TEXT NOT NULL,
    block_id  TEXT NOT NULL,
    title     TEXT NOT NULL DEFAULT '',
    body      TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE UNIQUE INDEX search_block_item ON search_block (item_kind, item_id, block_id);

CREATE VIRTUAL TABLE search_fts USING fts5 (
    title, body,
    content = 'search_block', content_rowid = 'id',
    tokenize = 'unicode61 remove_diacritics 2', prefix = '2 3'
);

CREATE TRIGGER search_block_insert AFTER INSERT ON search_block BEGIN
    INSERT INTO search_fts (rowid, title, body) VALUES (new.id, new.title, new.body);
END;

CREATE TRIGGER search_block_delete AFTER DELETE ON search_block BEGIN
    INSERT INTO search_fts (search_fts, rowid, title, body) VALUES ('delete', old.id, old.title, old.body);
END;

CREATE TRIGGER search_block_update AFTER UPDATE ON search_block BEGIN
    INSERT INTO search_fts (search_fts, rowid, title, body) VALUES ('delete', old.id, old.title, old.body);
    INSERT INTO search_fts (rowid, title, body) VALUES (new.id, new.title, new.body);
END;

-- Live updates ------------------------------------------------------------

-- A bounded replay window of content-free invalidations, committed with the write.
CREATE TABLE live_event (
    sequence INTEGER PRIMARY KEY AUTOINCREMENT,
    org_id TEXT NOT NULL REFERENCES org (org_id),
    event TEXT NOT NULL
) STRICT;
