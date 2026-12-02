-- Ordered linked-page groups and an invalidation token, updated in the same
-- transaction as each link or page-liveness mutation.
CREATE TABLE linked_page_epoch (id INTEGER PRIMARY KEY CHECK(id = 1), token BLOB NOT NULL) STRICT;
INSERT INTO linked_page_epoch VALUES (1, randomblob(16));
CREATE TABLE linked_page_group (
 org_id TEXT NOT NULL, issue_id TEXT NOT NULL, incoming INTEGER NOT NULL,
 page_id TEXT NOT NULL, linked_at TEXT NOT NULL, content INTEGER NOT NULL,
 explicit INTEGER NOT NULL, link_id TEXT NOT NULL,
 PRIMARY KEY (org_id, issue_id, incoming, page_id)
) STRICT;
CREATE INDEX linked_page_order ON linked_page_group (org_id, issue_id, incoming, linked_at DESC, page_id DESC);
CREATE INDEX link_page_pair ON link (org_id, source_kind, source_id, target_kind, target_id);
INSERT INTO linked_page_group
 SELECT org_id, CASE WHEN source_kind = 'issue' THEN source_id ELSE target_id END,
        CASE WHEN source_kind = 'page' THEN 1 ELSE 0 END,
        CASE WHEN source_kind = 'page' THEN source_id ELSE target_id END,
        MIN(created_at), MAX(origin = 'content'), MAX(origin = 'explicit'),
        COALESCE(MAX(CASE WHEN origin = 'explicit' THEN link_id END), '')
 FROM link WHERE (source_kind = 'issue' AND target_kind = 'page')
                  OR (source_kind = 'page' AND target_kind = 'issue')
 GROUP BY org_id, source_kind, source_id, target_kind, target_id;
CREATE TRIGGER linked_page_link_insert AFTER INSERT ON link BEGIN
 DELETE FROM linked_page_group WHERE org_id = NEW.org_id
 AND issue_id = CASE WHEN NEW.source_kind = 'issue' THEN NEW.source_id ELSE NEW.target_id END
 AND incoming = CASE WHEN NEW.source_kind = 'page' THEN 1 ELSE 0 END
 AND page_id = CASE WHEN NEW.source_kind = 'page' THEN NEW.source_id ELSE NEW.target_id END
 AND ((NEW.source_kind = 'issue' AND NEW.target_kind = 'page') OR (NEW.source_kind = 'page' AND NEW.target_kind = 'issue'));
 INSERT INTO linked_page_group
 SELECT org_id, CASE WHEN source_kind = 'issue' THEN source_id ELSE target_id END,
        CASE WHEN source_kind = 'page' THEN 1 ELSE 0 END,
        CASE WHEN source_kind = 'page' THEN source_id ELSE target_id END,
        MIN(created_at), MAX(origin = 'content'), MAX(origin = 'explicit'),
        COALESCE(MAX(CASE WHEN origin = 'explicit' THEN link_id END), '')
 FROM link WHERE org_id = NEW.org_id AND source_kind = NEW.source_kind AND source_id = NEW.source_id
 AND target_kind = NEW.target_kind AND target_id = NEW.target_id
 AND ((source_kind = 'issue' AND target_kind = 'page') OR (source_kind = 'page' AND target_kind = 'issue'))
 GROUP BY org_id, source_kind, source_id, target_kind, target_id;
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_link_delete AFTER DELETE ON link BEGIN
 DELETE FROM linked_page_group WHERE org_id = OLD.org_id
 AND issue_id = CASE WHEN OLD.source_kind = 'issue' THEN OLD.source_id ELSE OLD.target_id END
 AND incoming = CASE WHEN OLD.source_kind = 'page' THEN 1 ELSE 0 END
 AND page_id = CASE WHEN OLD.source_kind = 'page' THEN OLD.source_id ELSE OLD.target_id END
 AND ((OLD.source_kind = 'issue' AND OLD.target_kind = 'page') OR (OLD.source_kind = 'page' AND OLD.target_kind = 'issue'));
 INSERT INTO linked_page_group
 SELECT org_id, CASE WHEN source_kind = 'issue' THEN source_id ELSE target_id END,
        CASE WHEN source_kind = 'page' THEN 1 ELSE 0 END,
        CASE WHEN source_kind = 'page' THEN source_id ELSE target_id END,
        MIN(created_at), MAX(origin = 'content'), MAX(origin = 'explicit'),
        COALESCE(MAX(CASE WHEN origin = 'explicit' THEN link_id END), '')
 FROM link WHERE org_id = OLD.org_id AND source_kind = OLD.source_kind AND source_id = OLD.source_id
 AND target_kind = OLD.target_kind AND target_id = OLD.target_id
 AND ((source_kind = 'issue' AND target_kind = 'page') OR (source_kind = 'page' AND target_kind = 'issue'))
 GROUP BY org_id, source_kind, source_id, target_kind, target_id;
 UPDATE linked_page_epoch SET token = randomblob(16) WHERE id = 1;
END;
CREATE TRIGGER linked_page_link_update AFTER UPDATE ON link BEGIN
 DELETE FROM linked_page_group WHERE org_id = OLD.org_id
 AND issue_id = CASE WHEN OLD.source_kind = 'issue' THEN OLD.source_id ELSE OLD.target_id END
 AND incoming = CASE WHEN OLD.source_kind = 'page' THEN 1 ELSE 0 END
 AND page_id = CASE WHEN OLD.source_kind = 'page' THEN OLD.source_id ELSE OLD.target_id END
 AND ((OLD.source_kind = 'issue' AND OLD.target_kind = 'page') OR (OLD.source_kind = 'page' AND OLD.target_kind = 'issue'));
 INSERT INTO linked_page_group
 SELECT org_id, CASE WHEN source_kind = 'issue' THEN source_id ELSE target_id END,
        CASE WHEN source_kind = 'page' THEN 1 ELSE 0 END,
        CASE WHEN source_kind = 'page' THEN source_id ELSE target_id END,
        MIN(created_at), MAX(origin = 'content'), MAX(origin = 'explicit'),
        COALESCE(MAX(CASE WHEN origin = 'explicit' THEN link_id END), '')
 FROM link WHERE org_id = OLD.org_id AND source_kind = OLD.source_kind AND source_id = OLD.source_id
 AND target_kind = OLD.target_kind AND target_id = OLD.target_id
 AND ((source_kind = 'issue' AND target_kind = 'page') OR (source_kind = 'page' AND target_kind = 'issue'))
 GROUP BY org_id, source_kind, source_id, target_kind, target_id;
 DELETE FROM linked_page_group WHERE org_id = NEW.org_id
 AND issue_id = CASE WHEN NEW.source_kind = 'issue' THEN NEW.source_id ELSE NEW.target_id END
 AND incoming = CASE WHEN NEW.source_kind = 'page' THEN 1 ELSE 0 END
 AND page_id = CASE WHEN NEW.source_kind = 'page' THEN NEW.source_id ELSE NEW.target_id END
 AND ((NEW.source_kind = 'issue' AND NEW.target_kind = 'page') OR (NEW.source_kind = 'page' AND NEW.target_kind = 'issue'));
 INSERT INTO linked_page_group
 SELECT org_id, CASE WHEN source_kind = 'issue' THEN source_id ELSE target_id END,
        CASE WHEN source_kind = 'page' THEN 1 ELSE 0 END,
        CASE WHEN source_kind = 'page' THEN source_id ELSE target_id END,
        MIN(created_at), MAX(origin = 'content'), MAX(origin = 'explicit'),
        COALESCE(MAX(CASE WHEN origin = 'explicit' THEN link_id END), '')
 FROM link WHERE org_id = NEW.org_id AND source_kind = NEW.source_kind AND source_id = NEW.source_id
 AND target_kind = NEW.target_kind AND target_id = NEW.target_id
 AND ((source_kind = 'issue' AND target_kind = 'page') OR (source_kind = 'page' AND target_kind = 'issue'))
 GROUP BY org_id, source_kind, source_id, target_kind, target_id;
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
