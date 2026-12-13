-- Page templates (FR-36, BEN-54): a page marked as a template is offered when
-- a new page is created in its workspace; the new page copies its tree with
-- fresh block ids. The flag is a field (AD-12): last write wins.

ALTER TABLE page ADD COLUMN is_template INTEGER NOT NULL DEFAULT 0 CHECK (is_template IN (0, 1));
