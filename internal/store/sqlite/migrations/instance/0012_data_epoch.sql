-- The migration's Go step seeds a UUIDv7 on first open. Only restore rotates it.
CREATE TABLE data_epoch (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    epoch TEXT NOT NULL,
    restored_at TEXT
) STRICT;
