-- Versions of pages and issues (story 9, AD-11): full snapshots of the
-- tree and attributes, gzip-compressed JSON. Numbers are per item, only
-- grow and are never reused (version_item.next_number). Every org-file
-- table carries org_id.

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
