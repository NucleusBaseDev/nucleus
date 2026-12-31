-- What the Today read needs to say what waits for a person, and what changed
-- since the user last looked.

-- Whether an issue in this status waits for a person. Off until an admin
-- turns it on (issues.SetStatusWaits), in new projects too.
ALTER TABLE status ADD COLUMN waits_for_person INTEGER NOT NULL DEFAULT 0 CHECK (waits_for_person IN (0, 1));

-- A user's visits to Today, one row per workspace. Only issues.OpenToday
-- writes it: a read never does.
CREATE TABLE today_visit (
    org_id       TEXT NOT NULL REFERENCES org (org_id),
    workspace_id TEXT NOT NULL REFERENCES workspace (workspace_id),
    user_id      TEXT NOT NULL,
    -- When the user last opened Today.
    opened_at    TEXT NOT NULL,
    -- "Changed since you last looked" counts from here: an earlier opening.
    since_at     TEXT NOT NULL,
    PRIMARY KEY (workspace_id, user_id)
) STRICT;

-- The issues in the statuses that wait (IssuesStore.TodayIssues), and a
-- project's number of open issues, which is in every project read
-- (projectCols).
CREATE INDEX issue_project_status ON issue (project_id, status_id) WHERE trash_unit_id IS NULL;
-- What is due for a user (TodayIssues), and what they finished today
-- (IssuesStore.DoneToday).
CREATE INDEX issue_assignee_due ON issue (assignee_id, due_date) WHERE due_date IS NOT NULL;
CREATE INDEX issue_assignee_done ON issue (assignee_id, done_at) WHERE done_at IS NOT NULL;
