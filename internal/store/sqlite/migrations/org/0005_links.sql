-- The one link table, owned by internal/links (story 8, AD-29, CAP-8).
-- Content links are derived from the inline references of page content and
-- issue descriptions, keyed by source item and block; explicit links are
-- issue -> page links made by link commands. Every reference is an id, so
-- renames and moves break nothing. Every org-file table carries org_id.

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
    created_at      TEXT NOT NULL
) STRICT;

-- One row per (source, block, target, heading) per origin; NULL block ids
-- compare equal here.
CREATE UNIQUE INDEX link_unique ON link (
    origin, source_kind, source_id, COALESCE(source_block_id, ''),
    target_kind, target_id, COALESCE(target_block_id, '')
);
CREATE INDEX link_target ON link (target_kind, target_id, created_at);
CREATE INDEX link_source ON link (source_kind, source_id, created_at);
