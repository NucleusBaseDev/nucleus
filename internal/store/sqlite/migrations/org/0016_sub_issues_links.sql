-- Sub-issues and typed issue links (FR-42, FR-43; BEN-43, BEN-44).
-- An issue's parent is another issue of its project; cycles are refused by
-- issues.SetParent, never by the schema.
ALTER TABLE issue ADD COLUMN parent_id TEXT;
CREATE INDEX issue_parent ON issue (parent_id);

-- Typed issue -> issue links share the one link table (AD-29): origin
-- explicit, both kinds issue, link_type set and stored once in canonical
-- direction (relates ordered by lower id). Every other link keeps NULL.
ALTER TABLE link ADD COLUMN link_type TEXT CHECK (link_type IS NULL OR link_type IN ('blocks', 'duplicates', 'relates'));

-- One link per type between the same two issues, in its stored direction.
DROP INDEX link_unique;
CREATE UNIQUE INDEX link_unique ON link (
    origin, source_kind, source_id, COALESCE(source_block_id, ''),
    target_kind, target_id, COALESCE(target_block_id, ''), COALESCE(link_type, '')
);
