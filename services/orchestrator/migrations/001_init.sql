CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Cada tenant es un operador (casino) cliente de la plataforma.
CREATE TABLE IF NOT EXISTS tenants (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL,
    brand       jsonb NOT NULL DEFAULT '{}',   -- colores, logo, tono, idioma
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS licenses (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    jurisdiction   text NOT NULL,              -- "MX", "CA-ON", ...
    regulator      text NOT NULL DEFAULT '',
    license_number text NOT NULL,
    expires_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- Cuentas publicitarias del operador. Las credenciales se guardan cifradas (AES-256-GCM).
CREATE TABLE IF NOT EXISTS ad_accounts (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    platform             text NOT NULL CHECK (platform IN ('meta','google')),
    external_id          text NOT NULL,         -- act_123 / customer id
    config               jsonb NOT NULL DEFAULT '{}', -- page_id, login_customer_id, ...
    credentials_enc      bytea NOT NULL,
    certified_countries  text[] NOT NULL DEFAULT '{}',
    created_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, platform)
);

CREATE TABLE IF NOT EXISTS campaigns (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name               text NOT NULL,
    brief              jsonb NOT NULL,
    countries          text[] NOT NULL,
    platforms          text[] NOT NULL,
    language           text NOT NULL DEFAULT 'es',
    landing_url        text NOT NULL,
    daily_budget_cents bigint NOT NULL,
    currency           text NOT NULL DEFAULT 'USD',
    variants           int NOT NULL DEFAULT 3,
    age_min            int NOT NULL DEFAULT 18,
    auto_publish       boolean NOT NULL DEFAULT false,
    activate_on_publish boolean NOT NULL DEFAULT false,
    status             text NOT NULL DEFAULT 'queued',
    -- queued | generating | rendering | review | rejected | publishing | live | failed
    error              text NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS campaigns_status_idx ON campaigns(status);

CREATE TABLE IF NOT EXISTS creatives (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id  uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    variant      int NOT NULL,
    script       jsonb NOT NULL,
    compliance   jsonb NOT NULL DEFAULT '{}',
    videos       jsonb NOT NULL DEFAULT '{}',   -- formato -> {path, thumbnail}
    approved     boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, variant)
);

CREATE TABLE IF NOT EXISTS publications (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id  uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    creative_id  uuid REFERENCES creatives(id) ON DELETE CASCADE, -- NULL = recursos de campaña
    platform     text NOT NULL,
    external_ids jsonb NOT NULL DEFAULT '{}',
    status       text NOT NULL DEFAULT 'paused',
    metrics      jsonb NOT NULL DEFAULT '{}',
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS publications_campaign_idx ON publications(campaign_id);

CREATE TABLE IF NOT EXISTS events (
    id          bigserial PRIMARY KEY,
    campaign_id uuid REFERENCES campaigns(id) ON DELETE CASCADE,
    kind        text NOT NULL,
    data        jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
