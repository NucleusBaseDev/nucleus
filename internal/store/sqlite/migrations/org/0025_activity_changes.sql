-- The old and new value of each field a command changed, as a JSON list of
-- pipeline.FieldChange, written as they read at that moment. NULL for a
-- command that records none, and for every row from before this script.
ALTER TABLE activity ADD COLUMN changes TEXT;
