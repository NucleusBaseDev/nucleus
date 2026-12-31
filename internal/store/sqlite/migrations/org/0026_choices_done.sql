-- Who finished choosing in the choice lists of a page or an issue, one row per
-- item. A row goes when someone takes the mark away or the item is purged. A
-- later change to the choices leaves it: the read compares the digest.
CREATE TABLE choices_done (
    org_id     TEXT NOT NULL REFERENCES org (org_id),
    item_kind  TEXT NOT NULL CHECK (item_kind IN ('page', 'issue')),
    item_id    TEXT NOT NULL,
    -- Who marked it: a user, or an agent acting as one.
    user_id    TEXT NOT NULL,
    user_name  TEXT NOT NULL,
    actor_kind TEXT NOT NULL CHECK (actor_kind IN ('user', 'agent')),
    client     TEXT NOT NULL DEFAULT '',
    -- The identifier an agent gave itself, '' for none: a label, not proof.
    agent      TEXT NOT NULL DEFAULT '',
    -- The options and ticks at that moment (doc.ChoicesDigest).
    digest     TEXT NOT NULL,
    marked_at  TEXT NOT NULL,
    PRIMARY KEY (item_kind, item_id)
) STRICT;
