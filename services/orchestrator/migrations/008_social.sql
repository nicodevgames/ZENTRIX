-- Redes sociales: publicación orgánica automática (YouTube Shorts; luego Instagram, Facebook, TikTok, LinkedIn).
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS social jsonb NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS social_posts (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network      text NOT NULL,                      -- youtube | instagram | facebook | tiktok | linkedin
    creative_id  uuid REFERENCES creatives(id) ON DELETE SET NULL,
    campaign_id  uuid REFERENCES campaigns(id) ON DELETE SET NULL,
    slot         text NOT NULL,                      -- "2026-12-03 09:00" (hora local) o "manual <ts>"
    title        text NOT NULL DEFAULT '',
    caption      text NOT NULL DEFAULT '',
    status       text NOT NULL DEFAULT 'publishing', -- publishing | published | failed
    external_id  text NOT NULL DEFAULT '',
    url          text NOT NULL DEFAULT '',
    error        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    UNIQUE (tenant_id, network, slot)
);
CREATE INDEX IF NOT EXISTS social_posts_tenant_idx ON social_posts(tenant_id, created_at DESC);

-- Videos que el usuario no quiere publicar en redes.
CREATE TABLE IF NOT EXISTS social_skips (
    tenant_id   uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    creative_id uuid NOT NULL REFERENCES creatives(id) ON DELETE CASCADE,
    PRIMARY KEY (tenant_id, creative_id)
);
