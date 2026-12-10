-- The create-organization permission (FR-11): root grants and revokes it;
-- root itself always holds it, whatever this column says.
ALTER TABLE users ADD COLUMN can_create_org INTEGER NOT NULL DEFAULT 0 CHECK (can_create_org IN (0, 1));

-- Root's entries into organizations (FR-12, AD-5): one row per credential
-- (a session or a token), organization and UTC day, so the daily audit entry
-- is written once. Rows of earlier days are pruned as new ones are written.
CREATE TABLE root_access_days (
    credential TEXT NOT NULL,
    org_id     TEXT NOT NULL,
    day        TEXT NOT NULL,
    PRIMARY KEY (credential, org_id, day)
) STRICT;
