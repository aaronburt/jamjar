CREATE TABLE providers (
    id TEXT PRIMARY KEY,
    sealed BLOB NOT NULL,
    updated_at TEXT NOT NULL
) WITHOUT ROWID;
