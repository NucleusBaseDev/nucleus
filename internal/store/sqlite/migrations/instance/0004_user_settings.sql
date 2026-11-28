CREATE TABLE user_settings (
    user_id TEXT NOT NULL REFERENCES users(user_id),
    key TEXT NOT NULL,
    value INTEGER NOT NULL CHECK (value IN (0, 1)),
    PRIMARY KEY (user_id, key)
) STRICT;
