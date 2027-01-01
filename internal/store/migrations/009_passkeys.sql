CREATE TABLE passkey_owner (
    user_id BLOB NOT NULL
);

INSERT INTO passkey_owner (rowid, user_id) VALUES (1, randomblob(32));

CREATE TABLE passkeys (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    credential TEXT NOT NULL,
    created_at TEXT NOT NULL,
    last_used_at TEXT
) WITHOUT ROWID;
