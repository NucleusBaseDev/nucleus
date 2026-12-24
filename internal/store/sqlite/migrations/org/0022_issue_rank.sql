-- The order people give a project's issues by hand (AD-12): a fractional
-- index, compared as text. internal/issues/rank.go says how a rank is made.
-- Existing issues start newest first, the list's default order, counting down
-- from the middle of the range; trashed ones keep a place to come back to.
-- NOT NULL needs a default to add the column; every insert gives a rank.
ALTER TABLE issue ADD COLUMN rank TEXT NOT NULL DEFAULT '';
UPDATE issue SET rank = printf('%012d', 500000000000 - number);

-- The list sorted by hand, and the neighbours of a place in it.
CREATE INDEX issue_project_rank ON issue (project_id, rank, number DESC);
