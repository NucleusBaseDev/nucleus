-- Uploaded files (FR-25..FR-27, AD-20, BEN-53): one row per upload, owned
-- by the page or issue it was uploaded into. The bytes live once per
-- content in data/orgs/<org_id>/files/<sha256>, shared by every row with
-- that sha256; a blob is deleted only when no row names it.
-- unreferenced_since is set by the cleanup job when no current content,
-- retained version, comment or trash unit references the file, and cleared
-- when one does again; a row unreferenced for 24 h is deleted.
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
