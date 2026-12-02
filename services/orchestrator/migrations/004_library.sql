-- Biblioteca de video del cliente: sus videos de alta gama, cortados en clips y etiquetados por IA.
CREATE TABLE IF NOT EXISTS library_assets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    filename    text NOT NULL,
    path        text NOT NULL,
    size_bytes  bigint NOT NULL DEFAULT 0,
    duration_s  double precision NOT NULL DEFAULT 0,
    width       int NOT NULL DEFAULT 0,
    height      int NOT NULL DEFAULT 0,
    thumbnail   text NOT NULL DEFAULT '',
    summary     text NOT NULL DEFAULT '',
    status      text NOT NULL DEFAULT 'processing', -- processing | ready | failed
    error       text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS library_assets_tenant_idx ON library_assets(tenant_id);

CREATE TABLE IF NOT EXISTS library_clips (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_id    uuid NOT NULL REFERENCES library_assets(id) ON DELETE CASCADE,
    tenant_id   uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    idx         int NOT NULL,
    start_s     double precision NOT NULL,
    duration_s  double precision NOT NULL,
    thumbnail   text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    tags        text[] NOT NULL DEFAULT '{}',
    enabled     boolean NOT NULL DEFAULT true
);
CREATE INDEX IF NOT EXISTS library_clips_tenant_idx ON library_clips(tenant_id);

-- Cómo se crean los videos: ai | mix (biblioteca + IA) | own (videos propios tal cual)
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS creative_mode text NOT NULL DEFAULT 'ai';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS own_assets text[] NOT NULL DEFAULT '{}';
-- Variantes descartadas por el usuario en la previsualización.
ALTER TABLE creatives ADD COLUMN IF NOT EXISTS excluded boolean NOT NULL DEFAULT false;
