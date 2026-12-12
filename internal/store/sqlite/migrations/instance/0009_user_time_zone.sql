CREATE TABLE user_time_zone (
    user_id TEXT PRIMARY KEY REFERENCES users(user_id),
    time_zone TEXT NOT NULL
) STRICT;
