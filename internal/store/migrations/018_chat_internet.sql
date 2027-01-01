ALTER TABLE jobs ADD COLUMN internet TEXT NOT NULL DEFAULT 'offline' CHECK (internet IN ('offline', 'limited', 'full'));

ALTER TABLE jobs ADD COLUMN opened_sites TEXT NOT NULL DEFAULT '';
