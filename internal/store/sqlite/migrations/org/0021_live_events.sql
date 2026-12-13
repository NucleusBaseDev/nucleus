-- A bounded replay window of content-free invalidations, committed with the write.
CREATE TABLE live_event (
    sequence INTEGER PRIMARY KEY AUTOINCREMENT,
    org_id TEXT NOT NULL REFERENCES org (org_id),
    event TEXT NOT NULL
) STRICT;
