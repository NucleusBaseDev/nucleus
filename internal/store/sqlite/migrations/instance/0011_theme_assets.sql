CREATE TABLE theme_asset (
    id           TEXT PRIMARY KEY,
    org_id       TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    project_id   TEXT NOT NULL,
    content_type TEXT NOT NULL,
    content      BLOB NOT NULL
) STRICT;

CREATE INDEX theme_asset_org ON theme_asset(org_id);
