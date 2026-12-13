-- Instance invalidations carry no command payload, session id or credentials.
CREATE TABLE live_event (
    sequence INTEGER PRIMARY KEY AUTOINCREMENT,
    event TEXT NOT NULL
) STRICT;
