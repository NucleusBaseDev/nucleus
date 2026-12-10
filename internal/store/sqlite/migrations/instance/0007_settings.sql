-- Instance-level cascading settings (AD-6, BEN-30). Organization,
-- workspace and project rows live in each org file. Only `settings`
-- resolves them.
CREATE TABLE setting (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    locked     INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0, 1)),
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
) STRICT;
