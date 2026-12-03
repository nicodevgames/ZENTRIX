-- Estratega de mercado: configuración por cliente, remarketing, desglose por mercado e investigación.
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS strategy jsonb NOT NULL DEFAULT '{}';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS audience jsonb NOT NULL DEFAULT '{}';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS parent_id uuid REFERENCES campaigns(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS market_stats (
    campaign_id  uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    platform     text NOT NULL,
    dimension    text NOT NULL,          -- country | age | placement
    key          text NOT NULL,
    impressions  bigint NOT NULL DEFAULT 0,
    clicks       bigint NOT NULL DEFAULT 0,
    spend_micros bigint NOT NULL DEFAULT 0,
    conversions  double precision NOT NULL DEFAULT 0,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (campaign_id, platform, dimension, key)
);

CREATE TABLE IF NOT EXISTS research (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    status      text NOT NULL DEFAULT 'running',   -- running | ready | failed
    input       jsonb NOT NULL DEFAULT '{}',
    result      jsonb,
    error       text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX IF NOT EXISTS research_tenant_idx ON research(tenant_id, created_at DESC);
