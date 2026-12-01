-- Ajustes globales de la plataforma (p. ej. la clave de Claude), cifrados con MASTER_KEY.
CREATE TABLE IF NOT EXISTS settings (
    key        text PRIMARY KEY,
    value_enc  bytea NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Piloto automático por operador.
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS autopilot jsonb NOT NULL DEFAULT '{}';
-- Origen de la campaña: manual | autopilot
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS source text NOT NULL DEFAULT 'manual';

-- Tipo de cliente: 'operator' (casino B2C, exige licencia) | 'b2b' (proveedor de herramientas/servicios para casinos).
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'operator';
