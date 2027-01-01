ALTER TABLE jobs ADD COLUMN safety_check INTEGER NOT NULL DEFAULT 1 CHECK (safety_check IN (0, 1));

CREATE TABLE checks_with_unchecked (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    call_id TEXT NOT NULL,
    server TEXT NOT NULL,
    tool TEXT NOT NULL,
    arguments TEXT NOT NULL,
    reason TEXT NOT NULL,
    verdict TEXT NOT NULL CHECK (verdict IN ('allowed', 'refused', 'unclear', 'unchecked')),
    note TEXT NOT NULL,
    pending INTEGER NOT NULL CHECK (pending IN (0, 1)),
    answer TEXT NOT NULL DEFAULT '' CHECK (answer IN ('', 'allowed', 'denied')),
    started INTEGER NOT NULL DEFAULT 0 CHECK (started IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE (message_id, call_id)
);

INSERT INTO checks_with_unchecked
    (id, job_id, message_id, call_id, server, tool, arguments, reason, verdict, note, pending, answer, started, created_at)
SELECT id, job_id, message_id, call_id, server, tool, arguments, reason, verdict, note, pending, answer, started, created_at
FROM checks;

DROP TABLE checks;

ALTER TABLE checks_with_unchecked RENAME TO checks;

CREATE INDEX checks_by_job ON checks (job_id, id);

CREATE TABLE files (
    id TEXT PRIMARY KEY,
    message_id INTEGER REFERENCES messages (id) ON DELETE CASCADE,
    place INTEGER NOT NULL DEFAULT 0,
    name TEXT NOT NULL,
    size INTEGER NOT NULL,
    delivered INTEGER NOT NULL DEFAULT 0 CHECK (delivered IN (0, 1)),
    created_at TEXT NOT NULL
) WITHOUT ROWID;

CREATE INDEX files_by_message ON files (message_id, place);
