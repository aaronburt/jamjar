ALTER TABLE jobs ADD COLUMN memory INTEGER NOT NULL DEFAULT 1 CHECK (memory IN (0, 1));

CREATE TABLE notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    text TEXT NOT NULL,
    job_id INTEGER REFERENCES jobs (id) ON DELETE SET NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX notes_by_job ON notes (job_id);

CREATE TABLE note_requests (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER REFERENCES jobs (id) ON DELETE SET NULL,
    action TEXT NOT NULL CHECK (action IN ('add', 'change', 'remove')),
    note_id INTEGER REFERENCES notes (id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    created_at TEXT NOT NULL,
    CHECK ((action = 'add') = (note_id IS NULL))
);

CREATE INDEX note_requests_by_job ON note_requests (job_id);

CREATE UNIQUE INDEX note_requests_by_note ON note_requests (note_id) WHERE note_id IS NOT NULL;
