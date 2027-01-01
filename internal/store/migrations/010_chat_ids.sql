ALTER TABLE jobs ADD COLUMN public_id TEXT NOT NULL DEFAULT '';

UPDATE jobs SET public_id = lower(
    printf('%08x-%04x-7%03x-', unixepoch(created_at) * 1000 >> 16, unixepoch(created_at) * 1000 & 65535, id % 4096)
    || substr('89ab', abs(random() % 4) + 1, 1) || substr(hex(randomblob(2)), 2)
    || '-' || hex(randomblob(6))
);

CREATE UNIQUE INDEX jobs_by_public_id ON jobs (public_id);
