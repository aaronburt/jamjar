ALTER TABLE jobs ADD COLUMN summary TEXT NOT NULL DEFAULT '';
UPDATE jobs SET titled_through = 0;
