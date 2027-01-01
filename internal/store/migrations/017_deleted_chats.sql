CREATE TABLE folders_to_remove (
    job_id INTEGER PRIMARY KEY
);

ALTER TABLE notes ADD COLUMN chat_deleted INTEGER NOT NULL DEFAULT 0 CHECK (chat_deleted IN (0, 1));
