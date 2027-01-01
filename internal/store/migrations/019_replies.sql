CREATE TABLE replies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    place INTEGER NOT NULL,
    shown INTEGER NOT NULL CHECK (shown IN (0, 1)),
    status TEXT NOT NULL DEFAULT '',
    status_note TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    UNIQUE (message_id, place)
);

CREATE UNIQUE INDEX shown_replies ON replies (message_id) WHERE shown = 1;

ALTER TABLE messages ADD COLUMN set_aside INTEGER REFERENCES replies (id) ON DELETE CASCADE;

CREATE INDEX messages_set_aside ON messages (set_aside) WHERE set_aside IS NOT NULL;
