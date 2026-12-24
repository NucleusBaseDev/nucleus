-- Browsers that have signed in as a user (AD-33, NFR-9): each has its own
-- sign-in limit for that user, so failures elsewhere can't lock it out. Only
-- the SHA-256 of the 256-bit cookie value is stored. A browser several users
-- sign in from has a value, and a row, for each.
CREATE TABLE user_browsers (
    browser_hash    TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users (user_id),
    created_at      TEXT NOT NULL,
    last_sign_in_at TEXT NOT NULL
) STRICT;

-- For forgetting a user's expired, oldest or other browsers.
CREATE INDEX user_browsers_user ON user_browsers (user_id, last_sign_in_at);
