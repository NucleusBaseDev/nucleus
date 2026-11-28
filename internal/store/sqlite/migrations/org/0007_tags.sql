-- The AI and Non-AI tags (story 11, CAP-9): a folder or page carries one, or
-- none (NULL). A folder's tag applies beneath it, and the nearest tag up the
-- folder chain wins. folder.purpose (FR-35) exists since 0002.

ALTER TABLE folder ADD COLUMN tag TEXT CHECK (tag IN ('ai', 'non_ai'));
ALTER TABLE page ADD COLUMN tag TEXT CHECK (tag IN ('ai', 'non_ai'));
