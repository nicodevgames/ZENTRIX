-- Objetivo de la campaña: clicks | leads | registrations | purchases
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS goal text NOT NULL DEFAULT 'clicks';
