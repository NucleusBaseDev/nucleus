-- Upgrade v9 databases as well as fresh installations. Backfill each group once;
-- subsequent mutations maintain counts and use ordered indexes for extrema.
ALTER TABLE linked_page_group ADD COLUMN content_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE linked_page_group ADD COLUMN explicit_count INTEGER NOT NULL DEFAULT 0;
CREATE INDEX link_page_pair_time ON link (org_id, source_kind, source_id, target_kind, target_id, created_at);
CREATE INDEX link_page_pair_explicit ON link (org_id, source_kind, source_id, target_kind, target_id, link_id DESC) WHERE origin = 'explicit';
UPDATE linked_page_group SET
 content_count = (SELECT count(*) FROM link WHERE link.org_id = linked_page_group.org_id
   AND source_kind = CASE WHEN incoming = 1 THEN 'page' ELSE 'issue' END
   AND source_id = CASE WHEN incoming = 1 THEN page_id ELSE issue_id END
   AND target_kind = CASE WHEN incoming = 1 THEN 'issue' ELSE 'page' END
   AND target_id = CASE WHEN incoming = 1 THEN issue_id ELSE page_id END AND origin = 'content'),
 explicit_count = (SELECT count(*) FROM link WHERE link.org_id = linked_page_group.org_id
   AND source_kind = CASE WHEN incoming = 1 THEN 'page' ELSE 'issue' END
   AND source_id = CASE WHEN incoming = 1 THEN page_id ELSE issue_id END
   AND target_kind = CASE WHEN incoming = 1 THEN 'issue' ELSE 'page' END
   AND target_id = CASE WHEN incoming = 1 THEN issue_id ELSE page_id END AND origin = 'explicit');
DROP TRIGGER linked_page_link_insert;
DROP TRIGGER linked_page_link_delete;
DROP TRIGGER linked_page_link_update;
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
