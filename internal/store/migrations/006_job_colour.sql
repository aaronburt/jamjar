ALTER TABLE jobs ADD COLUMN jam TEXT NOT NULL DEFAULT 'raspberry'
    CHECK (jam IN ('raspberry', 'apricot', 'greengage', 'blackcurrant', 'blueberry'));

UPDATE jobs SET jam = CASE (SELECT count(*) FROM jobs AS earlier WHERE earlier.id < jobs.id) % 5
    WHEN 0 THEN 'raspberry'
    WHEN 1 THEN 'apricot'
    WHEN 2 THEN 'greengage'
    WHEN 3 THEN 'blackcurrant'
    ELSE 'blueberry'
END;
