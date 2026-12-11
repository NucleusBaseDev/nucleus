-- Issue assignee, labels and due date (FR-41; BEN-40, BEN-41, BEN-42).
-- The assignee is a user id of instance.db: membership is checked by the
-- command, never by a foreign key across files. The due date is a calendar
-- date, YYYY-MM-DD, with no time and no zone.
ALTER TABLE issue ADD COLUMN assignee_id TEXT;
ALTER TABLE issue ADD COLUMN due_date TEXT CHECK (due_date IS NULL OR length(due_date) = 10);

-- The labels an issue carries, each one of its project's labels. Deleting a
-- label deletes its rows here (FR-45).
CREATE TABLE issue_label (
    org_id   TEXT NOT NULL REFERENCES org (org_id),
    issue_id TEXT NOT NULL REFERENCES issue (issue_id),
    label_id TEXT NOT NULL REFERENCES label (label_id),
    PRIMARY KEY (issue_id, label_id)
) STRICT;

CREATE INDEX issue_label_label ON issue_label (label_id);
