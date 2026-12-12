-- The search index (FR-52, FR-53, AD-24): one row per item title (block_id
-- '') and per text block of its tree, kept by the search module's derived
-- step inside each write. search_fts indexes it as external content; the
-- triggers keep the two in step. Existing items are indexed by this
-- migration's Go step.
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
