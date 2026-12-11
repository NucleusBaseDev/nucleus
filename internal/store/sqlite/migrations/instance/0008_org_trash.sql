-- An organization in the instance trash (FR-20, BEN-39, AD-28): who moved
-- it there and when. Its file moves to data/trash/orgs/ after the commit.
ALTER TABLE org_registry ADD COLUMN trashed_by TEXT;
ALTER TABLE org_registry ADD COLUMN trashed_label TEXT;
ALTER TABLE org_registry ADD COLUMN trashed_at TEXT;
