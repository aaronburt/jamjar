CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

ALTER TABLE jobs ADD COLUMN model TEXT NOT NULL DEFAULT '';
