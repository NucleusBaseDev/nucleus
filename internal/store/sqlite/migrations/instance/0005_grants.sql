-- Grants (AD-3, AD-4, FR-10): one role per user on one organization,
-- workspace, project or KB. A grant covers everything inside its resource;
-- grants only add access. Grants on a resource that is gone are ignored by
-- access, so no cross-file foreign key is needed.
CREATE TABLE grants (
    user_id       TEXT NOT NULL REFERENCES users (user_id),
    org_id        TEXT NOT NULL,
    resource_kind TEXT NOT NULL CHECK (resource_kind IN ('org', 'workspace', 'project', 'kb')),
    resource_id   TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'editor', 'read_only')),
    granted_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    PRIMARY KEY (user_id, resource_kind, resource_id)
) STRICT;

CREATE INDEX grants_resource ON grants (org_id, resource_kind, resource_id);

-- The account that created a user (FR-8). A non-root admin's users list
-- shows the accounts they created; NULL for accounts made before this
-- migration and for accounts root set up at install.
ALTER TABLE users ADD COLUMN created_by TEXT;
