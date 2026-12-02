-- Varias cuentas publicitarias por plataforma y por cliente.
ALTER TABLE ad_accounts DROP CONSTRAINT IF EXISTS ad_accounts_tenant_id_platform_key;
ALTER TABLE ad_accounts ADD COLUMN IF NOT EXISTS label text NOT NULL DEFAULT '';
ALTER TABLE ad_accounts ADD COLUMN IF NOT EXISTS is_default boolean NOT NULL DEFAULT false;
-- Salud según Meta / Google: unknown | active | disabled | payment | review | closed | error
ALTER TABLE ad_accounts ADD COLUMN IF NOT EXISTS health text NOT NULL DEFAULT 'unknown';
ALTER TABLE ad_accounts ADD COLUMN IF NOT EXISTS health_detail text NOT NULL DEFAULT '';
ALTER TABLE ad_accounts ADD COLUMN IF NOT EXISTS health_checked_at timestamptz;
CREATE UNIQUE INDEX IF NOT EXISTS ad_accounts_tenant_ext_idx ON ad_accounts(tenant_id, platform, external_id);
UPDATE ad_accounts SET is_default = true
  WHERE id IN (SELECT DISTINCT ON (tenant_id, platform) id FROM ad_accounts ORDER BY tenant_id, platform, created_at)
    AND NOT EXISTS (SELECT 1 FROM ad_accounts b WHERE b.tenant_id = ad_accounts.tenant_id AND b.platform = ad_accounts.platform AND b.is_default);

-- Cuenta elegida por campaña (plataforma -> id de ad_accounts) y cuenta usada en cada publicación.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS ad_account_ids jsonb NOT NULL DEFAULT '{}';
ALTER TABLE publications ADD COLUMN IF NOT EXISTS ad_account_id uuid REFERENCES ad_accounts(id) ON DELETE SET NULL;
