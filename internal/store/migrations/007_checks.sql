CREATE TABLE checks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    call_id TEXT NOT NULL,
    server TEXT NOT NULL,
    tool TEXT NOT NULL,
    arguments TEXT NOT NULL,
    reason TEXT NOT NULL,
    verdict TEXT NOT NULL CHECK (verdict IN ('allowed', 'refused', 'unclear')),
    note TEXT NOT NULL,
    pending INTEGER NOT NULL CHECK (pending IN (0, 1)),
    answer TEXT NOT NULL DEFAULT '' CHECK (answer IN ('', 'allowed', 'denied')),
    started INTEGER NOT NULL DEFAULT 0 CHECK (started IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE (message_id, call_id)
);

CREATE INDEX checks_by_job ON checks (job_id, id);
