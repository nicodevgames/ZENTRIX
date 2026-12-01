package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Store struct{ db *pgxpool.Pool }

var ErrNotFound = errors.New("no encontrado")

func OpenStore(ctx context.Context, url string) (*Store, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	for i := 0; ; i++ {
		if err = db.Ping(ctx); err == nil {
			break
		}
		if i == 30 {
			return nil, fmt.Errorf("postgres no responde: %w", err)
		}
		time.Sleep(time.Second)
	}
	return &Store{db: db}, nil
}

func (s *Store) Migrate(ctx context.Context) error {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if _, err := s.db.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	for _, n := range names {
		var done bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)`, n).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		sql, _ := migrationsFS.ReadFile("migrations/" + n)
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("migración %s: %w", n, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(name) VALUES ($1)`, n); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

// ---------- modelos ----------

type Tenant struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Kind      string          `json:"kind"` // operator | b2b
	Brand     json.RawMessage `json:"brand"`
	CreatedAt time.Time       `json:"created_at"`
}

type License struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	Jurisdiction  string     `json:"jurisdiction"`
	Regulator     string     `json:"regulator"`
	LicenseNumber string     `json:"license_number"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
}

type AdAccount struct {
	ID                 string          `json:"id"`
	TenantID           string          `json:"tenant_id"`
	Platform           string          `json:"platform"`
	ExternalID         string          `json:"external_id"`
	Config             json.RawMessage `json:"config"`
	CredentialsEnc     []byte          `json:"-"`
	CertifiedCountries []string        `json:"certified_countries"`
}

type Campaign struct {
	ID                string          `json:"id"`
	TenantID          string          `json:"tenant_id"`
	Name              string          `json:"name"`
	Brief             json.RawMessage `json:"brief"`
	Countries         []string        `json:"countries"`
	Platforms         []string        `json:"platforms"`
	Language          string          `json:"language"`
	LandingURL        string          `json:"landing_url"`
	DailyBudgetCents  int64           `json:"daily_budget_cents"`
	Currency          string          `json:"currency"`
	Variants          int             `json:"variants"`
	AgeMin            int             `json:"age_min"`
	AutoPublish       bool            `json:"auto_publish"`
	ActivateOnPublish bool            `json:"activate_on_publish"`
	Status            string          `json:"status"`
	Goal              string          `json:"goal"` // clicks | leads | registrations | purchases
	Error             string          `json:"error"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type Creative struct {
	ID         string          `json:"id"`
	CampaignID string          `json:"campaign_id"`
	Variant    int             `json:"variant"`
	Script     json.RawMessage `json:"script"`
	Compliance json.RawMessage `json:"compliance"`
	Videos     json.RawMessage `json:"videos"`
	Approved   bool            `json:"approved"`
}

type Publication struct {
	ID          string          `json:"id"`
	CampaignID  string          `json:"campaign_id"`
	CreativeID  *string         `json:"creative_id"`
	Platform    string          `json:"platform"`
	ExternalIDs json.RawMessage `json:"external_ids"`
	Status      string          `json:"status"`
	Metrics     json.RawMessage `json:"metrics"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// ---------- tenants ----------

func (s *Store) CreateTenant(ctx context.Context, name, kind string, brand json.RawMessage) (*Tenant, error) {
	if len(brand) == 0 {
		brand = json.RawMessage(`{}`)
	}
	t := &Tenant{Name: name, Kind: kind, Brand: brand}
	err := s.db.QueryRow(ctx, `INSERT INTO tenants(name, kind, brand) VALUES ($1,$2,$3) RETURNING id, created_at`, name, kind, brand).Scan(&t.ID, &t.CreatedAt)
	return t, err
}

func (s *Store) GetTenant(ctx context.Context, id string) (*Tenant, error) {
	t := &Tenant{}
	err := s.db.QueryRow(ctx, `SELECT id, name, kind, brand, created_at FROM tenants WHERE id=$1`, id).Scan(&t.ID, &t.Name, &t.Kind, &t.Brand, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

func (s *Store) AddLicense(ctx context.Context, l *License) error {
	return s.db.QueryRow(ctx, `INSERT INTO licenses(tenant_id, jurisdiction, regulator, license_number, expires_at) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		l.TenantID, l.Jurisdiction, l.Regulator, l.LicenseNumber, l.ExpiresAt).Scan(&l.ID)
}

func (s *Store) Licenses(ctx context.Context, tenantID string) ([]License, error) {
	rows, err := s.db.Query(ctx, `SELECT id, tenant_id, jurisdiction, regulator, license_number, expires_at FROM licenses WHERE tenant_id=$1`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (License, error) {
		var l License
		err := r.Scan(&l.ID, &l.TenantID, &l.Jurisdiction, &l.Regulator, &l.LicenseNumber, &l.ExpiresAt)
		return l, err
	})
}

func (s *Store) UpsertAdAccount(ctx context.Context, a *AdAccount) error {
	if len(a.Config) == 0 {
		a.Config = json.RawMessage(`{}`)
	}
	return s.db.QueryRow(ctx, `
		INSERT INTO ad_accounts(tenant_id, platform, external_id, config, credentials_enc, certified_countries)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id, platform) DO UPDATE SET external_id=EXCLUDED.external_id, config=EXCLUDED.config,
			credentials_enc=EXCLUDED.credentials_enc, certified_countries=EXCLUDED.certified_countries
		RETURNING id`,
		a.TenantID, a.Platform, a.ExternalID, a.Config, a.CredentialsEnc, a.CertifiedCountries).Scan(&a.ID)
}

func (s *Store) AdAccounts(ctx context.Context, tenantID string) ([]AdAccount, error) {
	rows, err := s.db.Query(ctx, `SELECT id, tenant_id, platform, external_id, config, credentials_enc, certified_countries FROM ad_accounts WHERE tenant_id=$1`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdAccount, error) {
		var a AdAccount
		err := r.Scan(&a.ID, &a.TenantID, &a.Platform, &a.ExternalID, &a.Config, &a.CredentialsEnc, &a.CertifiedCountries)
		return a, err
	})
}

// ---------- campañas ----------

const campaignCols = `id, tenant_id, name, brief, countries, platforms, language, landing_url, daily_budget_cents, currency,
	variants, age_min, auto_publish, activate_on_publish, status, error, created_at, updated_at, goal`

func scanCampaign(r pgx.Row) (*Campaign, error) {
	c := &Campaign{}
	err := r.Scan(&c.ID, &c.TenantID, &c.Name, &c.Brief, &c.Countries, &c.Platforms, &c.Language, &c.LandingURL,
		&c.DailyBudgetCents, &c.Currency, &c.Variants, &c.AgeMin, &c.AutoPublish, &c.ActivateOnPublish, &c.Status, &c.Error, &c.CreatedAt, &c.UpdatedAt, &c.Goal)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateCampaign(ctx context.Context, c *Campaign) error {
	return s.db.QueryRow(ctx, `
		INSERT INTO campaigns(tenant_id, name, brief, countries, platforms, language, landing_url, daily_budget_cents, currency,
			variants, age_min, auto_publish, activate_on_publish, goal)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id, status, created_at, updated_at`,
		c.TenantID, c.Name, c.Brief, c.Countries, c.Platforms, c.Language, c.LandingURL, c.DailyBudgetCents, c.Currency,
		c.Variants, c.AgeMin, c.AutoPublish, c.ActivateOnPublish, goalOr(c.Goal)).Scan(&c.ID, &c.Status, &c.CreatedAt, &c.UpdatedAt)
}

func (s *Store) GetCampaign(ctx context.Context, id string) (*Campaign, error) {
	return scanCampaign(s.db.QueryRow(ctx, `SELECT `+campaignCols+` FROM campaigns WHERE id=$1`, id))
}

func (s *Store) ListCampaigns(ctx context.Context, tenantID string) ([]*Campaign, error) {
	rows, err := s.db.Query(ctx, `SELECT `+campaignCols+` FROM campaigns WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Campaign
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ClaimCampaign toma de forma atómica una campaña en estado `from` y la pasa a `to`.
// Varias réplicas del orquestador pueden correr a la vez sin pisarse.
func (s *Store) ClaimCampaign(ctx context.Context, from, to string) (*Campaign, error) {
	return scanCampaign(s.db.QueryRow(ctx, `
		UPDATE campaigns SET status=$2, updated_at=now()
		WHERE id = (SELECT id FROM campaigns WHERE status=$1 ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING `+campaignCols, from, to))
}

func (s *Store) SetCampaignStatus(ctx context.Context, id, status, errMsg string) error {
	_, err := s.db.Exec(ctx, `UPDATE campaigns SET status=$2, error=$3, updated_at=now() WHERE id=$1`, id, status, errMsg)
	return err
}

// TransitionCampaign cambia el estado solo si está en `from` (evita carreras con el worker).
func (s *Store) TransitionCampaign(ctx context.Context, id, from, to string) (bool, error) {
	tag, err := s.db.Exec(ctx, `UPDATE campaigns SET status=$3, updated_at=now() WHERE id=$1 AND status=$2`, id, from, to)
	return tag.RowsAffected() == 1, err
}

func (s *Store) CampaignsByStatus(ctx context.Context, status string) ([]*Campaign, error) {
	rows, err := s.db.Query(ctx, `SELECT `+campaignCols+` FROM campaigns WHERE status=$1`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Campaign
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------- creativos y publicaciones ----------

func (s *Store) UpsertCreative(ctx context.Context, cr *Creative) error {
	if len(cr.Compliance) == 0 {
		cr.Compliance = json.RawMessage(`{}`)
	}
	if len(cr.Videos) == 0 {
		cr.Videos = json.RawMessage(`{}`)
	}
	return s.db.QueryRow(ctx, `
		INSERT INTO creatives(campaign_id, variant, script, compliance, videos, approved) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (campaign_id, variant) DO UPDATE SET script=EXCLUDED.script, compliance=EXCLUDED.compliance,
			videos=EXCLUDED.videos, approved=EXCLUDED.approved
		RETURNING id`, cr.CampaignID, cr.Variant, cr.Script, cr.Compliance, cr.Videos, cr.Approved).Scan(&cr.ID)
}

func (s *Store) Creatives(ctx context.Context, campaignID string) ([]Creative, error) {
	rows, err := s.db.Query(ctx, `SELECT id, campaign_id, variant, script, compliance, videos, approved FROM creatives WHERE campaign_id=$1 ORDER BY variant`, campaignID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Creative, error) {
		var c Creative
		err := r.Scan(&c.ID, &c.CampaignID, &c.Variant, &c.Script, &c.Compliance, &c.Videos, &c.Approved)
		return c, err
	})
}

func (s *Store) AddPublication(ctx context.Context, p *Publication) error {
	return s.db.QueryRow(ctx, `INSERT INTO publications(campaign_id, creative_id, platform, external_ids, status) VALUES ($1,$2,$3,$4,$5) RETURNING id, updated_at`,
		p.CampaignID, p.CreativeID, p.Platform, p.ExternalIDs, p.Status).Scan(&p.ID, &p.UpdatedAt)
}

func (s *Store) Publications(ctx context.Context, campaignID string) ([]Publication, error) {
	rows, err := s.db.Query(ctx, `SELECT id, campaign_id, creative_id, platform, external_ids, status, metrics, updated_at FROM publications WHERE campaign_id=$1 ORDER BY platform, creative_id`, campaignID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Publication, error) {
		var p Publication
		err := r.Scan(&p.ID, &p.CampaignID, &p.CreativeID, &p.Platform, &p.ExternalIDs, &p.Status, &p.Metrics, &p.UpdatedAt)
		return p, err
	})
}

func (s *Store) UpdatePublication(ctx context.Context, id, status string, metrics json.RawMessage) error {
	if metrics == nil {
		_, err := s.db.Exec(ctx, `UPDATE publications SET status=$2, updated_at=now() WHERE id=$1`, id, status)
		return err
	}
	_, err := s.db.Exec(ctx, `UPDATE publications SET status=$2, metrics=$3, updated_at=now() WHERE id=$1`, id, status, metrics)
	return err
}

func (s *Store) LogEvent(ctx context.Context, campaignID, kind string, data any) {
	b, _ := json.Marshal(data)
	s.db.Exec(ctx, `INSERT INTO events(campaign_id, kind, data) VALUES ($1,$2,$3)`, campaignID, kind, b)
}

type Event struct {
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}

func (s *Store) Events(ctx context.Context, campaignID string) ([]Event, error) {
	rows, err := s.db.Query(ctx, `SELECT kind, data, created_at FROM events WHERE campaign_id=$1 ORDER BY id`, campaignID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Event, error) {
		var e Event
		err := r.Scan(&e.Kind, &e.Data, &e.CreatedAt)
		return e, err
	})
}

// ---------- ajustes ----------

func (s *Store) SetSetting(ctx context.Context, key string, enc []byte) error {
	_, err := s.db.Exec(ctx, `INSERT INTO settings(key, value_enc) VALUES ($1,$2)
		ON CONFLICT (key) DO UPDATE SET value_enc=EXCLUDED.value_enc, updated_at=now()`, key, enc)
	return err
}

func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM settings WHERE key=$1`, key)
	return err
}

func (s *Store) GetSetting(ctx context.Context, key string) ([]byte, time.Time, error) {
	var b []byte
	var t time.Time
	err := s.db.QueryRow(ctx, `SELECT value_enc, updated_at FROM settings WHERE key=$1`, key).Scan(&b, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, t, ErrNotFound
	}
	return b, t, err
}

// ---------- operadores (extra) ----------

type TenantSummary struct {
	Tenant
	Licenses  int  `json:"licenses"`
	Accounts  int  `json:"ad_accounts"`
	Campaigns int  `json:"campaigns"`
	Autopilot bool `json:"autopilot"`
}

func (s *Store) ListTenants(ctx context.Context) ([]TenantSummary, error) {
	rows, err := s.db.Query(ctx, `
		SELECT t.id, t.name, t.kind, t.brand, t.created_at,
			(SELECT count(*) FROM licenses l WHERE l.tenant_id=t.id),
			(SELECT count(*) FROM ad_accounts a WHERE a.tenant_id=t.id),
			(SELECT count(*) FROM campaigns c WHERE c.tenant_id=t.id),
			COALESCE(t.autopilot->>'enabled','false') = 'true'
		FROM tenants t ORDER BY t.created_at DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TenantSummary, error) {
		var t TenantSummary
		err := r.Scan(&t.ID, &t.Name, &t.Kind, &t.Brand, &t.CreatedAt, &t.Licenses, &t.Accounts, &t.Campaigns, &t.Autopilot)
		return t, err
	})
}

func (s *Store) UpdateTenant(ctx context.Context, id, name, kind string, brand json.RawMessage) error {
	tag, err := s.db.Exec(ctx, `UPDATE tenants SET name=$2, kind=$3, brand=$4 WHERE id=$1`, id, name, kind, brand)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) DeleteLicense(ctx context.Context, tenantID, id string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM licenses WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) DeleteAdAccount(ctx context.Context, tenantID, platform string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM ad_accounts WHERE tenant_id=$1 AND platform=$2`, tenantID, platform)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ListAllCampaigns: todas las campañas (opcionalmente de un operador) con el nombre del operador.
type CampaignRow struct {
	*Campaign
	TenantName string `json:"tenant_name"`
}

func (s *Store) ListAllCampaigns(ctx context.Context, tenantID string) ([]CampaignRow, error) {
	q := `SELECT ` + prefixed("c", campaignCols) + `, t.name FROM campaigns c JOIN tenants t ON t.id=c.tenant_id`
	args := []any{}
	if tenantID != "" {
		q += ` WHERE c.tenant_id=$1`
		args = append(args, tenantID)
	}
	rows, err := s.db.Query(ctx, q+` ORDER BY c.created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CampaignRow
	for rows.Next() {
		c := &Campaign{}
		var tn string
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Name, &c.Brief, &c.Countries, &c.Platforms, &c.Language, &c.LandingURL,
			&c.DailyBudgetCents, &c.Currency, &c.Variants, &c.AgeMin, &c.AutoPublish, &c.ActivateOnPublish, &c.Status, &c.Error,
			&c.CreatedAt, &c.UpdatedAt, &c.Goal, &tn); err != nil {
			return nil, err
		}
		out = append(out, CampaignRow{c, tn})
	}
	return out, rows.Err()
}

func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}

type Overview struct {
	Tenants     int            `json:"tenants"`
	Campaigns   int            `json:"campaigns"`
	ByStatus    map[string]int `json:"by_status"`
	Creatives   int            `json:"creatives"`
	ActiveAds   int            `json:"active_ads"`
	Impressions int64          `json:"impressions"`
	Clicks      int64          `json:"clicks"`
	SpendMicros int64          `json:"spend_micros"`
	Conversions float64        `json:"conversions"`
}

func (s *Store) Overview(ctx context.Context) (*Overview, error) {
	o := &Overview{ByStatus: map[string]int{}}
	if err := s.db.QueryRow(ctx, `SELECT (SELECT count(*) FROM tenants), (SELECT count(*) FROM campaigns),
		(SELECT count(*) FROM creatives WHERE approved), (SELECT count(*) FROM publications WHERE creative_id IS NOT NULL AND status='active')`).
		Scan(&o.Tenants, &o.Campaigns, &o.Creatives, &o.ActiveAds); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(sum((metrics->>'impressions')::bigint),0), COALESCE(sum((metrics->>'clicks')::bigint),0),
		COALESCE(sum((metrics->>'spend_micros')::bigint),0), COALESCE(sum((metrics->>'conversions')::float8),0)
		FROM publications WHERE creative_id IS NOT NULL AND metrics ? 'impressions'`).
		Scan(&o.Impressions, &o.Clicks, &o.SpendMicros, &o.Conversions); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT status, count(*) FROM campaigns GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		o.ByStatus[st] = n
	}
	return o, rows.Err()
}

// ---------- modo de publicación ----------

const SettingAdsMode = "ads_mode" // "live" | "sandbox" (no es secreto: se guarda en claro)

var DefaultAdsMode = "live"

func (s *Store) AdsMode(ctx context.Context) string {
	b, _, err := s.GetSetting(ctx, SettingAdsMode)
	if err != nil || (string(b) != "live" && string(b) != "sandbox") {
		return DefaultAdsMode
	}
	return string(b)
}

func (s *Store) DeleteTenant(ctx context.Context, id string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) DeleteCampaign(ctx context.Context, id string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---------- objetivos y aprendizaje ----------

var validGoals = map[string]bool{"clicks": true, "leads": true, "registrations": true, "purchases": true}

func goalOr(g string) string {
	if validGoals[g] {
		return g
	}
	return "clicks"
}

// AngleStat: rendimiento acumulado de un ángulo creativo de un cliente.
type AngleStat struct {
	Angle       string  `json:"angle"`
	Headline    string  `json:"headline"`
	Variants    int     `json:"variants"`
	Impressions int64   `json:"impressions"`
	Clicks      int64   `json:"clicks"`
	Conversions float64 `json:"conversions"`
	SpendMicros int64   `json:"spend_micros"`
	CTR         float64 `json:"ctr"`
	ConvRate    float64 `json:"conv_rate"` // conversiones por cada 1000 impresiones
	Verdict     string  `json:"verdict"`   // winner | loser | testing
}

// TenantAngleStats agrega las métricas reales por ángulo. Las métricas del modo prueba
// solo se usan si la plataforma está en modo prueba (para no aprender de datos ficticios).
func (s *Store) TenantAngleStats(ctx context.Context, tenantID string, includeSandbox bool) ([]AngleStat, error) {
	rows, err := s.db.Query(ctx, `
		SELECT cr.script->>'angle', max(cr.script->>'headline'), count(DISTINCT cr.id),
			COALESCE(sum((p.metrics->>'impressions')::bigint),0), COALESCE(sum((p.metrics->>'clicks')::bigint),0),
			COALESCE(sum((p.metrics->>'conversions')::float8),0), COALESCE(sum((p.metrics->>'spend_micros')::bigint),0)
		FROM creatives cr
		JOIN campaigns c ON c.id = cr.campaign_id
		JOIN publications p ON p.creative_id = cr.id
		WHERE c.tenant_id = $1 AND p.metrics ? 'impressions' AND COALESCE(cr.script->>'angle','') <> ''
			AND ($2 OR COALESCE(p.external_ids->>'_sandbox','') <> '1')
		GROUP BY 1 ORDER BY 4 DESC LIMIT 100`, tenantID, includeSandbox)
	if err != nil {
		return nil, err
	}
	stats, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AngleStat, error) {
		var a AngleStat
		err := r.Scan(&a.Angle, &a.Headline, &a.Variants, &a.Impressions, &a.Clicks, &a.Conversions, &a.SpendMicros)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	ClassifyAngles(stats, 1000)
	return stats, nil
}

// ClassifyAngles marca ganadores y perdedores entre los ángulos con volumen suficiente.
// Si hay conversiones se compara por conversiones/impresión; si no, por CTR.
func ClassifyAngles(stats []AngleStat, minImpr int64) {
	useConv := false
	for i := range stats {
		a := &stats[i]
		if a.Impressions > 0 {
			a.CTR = float64(a.Clicks) / float64(a.Impressions)
			a.ConvRate = a.Conversions * 1000 / float64(a.Impressions)
		}
		if a.Conversions > 0 {
			useConv = true
		}
		a.Verdict = "testing"
	}
	score := func(a AngleStat) float64 {
		if useConv {
			return a.ConvRate
		}
		return a.CTR
	}
	var best float64
	n := 0
	for _, a := range stats {
		if a.Impressions >= minImpr {
			n++
			best = max(best, score(a))
		}
	}
	if n < 2 || best == 0 {
		return
	}
	for i := range stats {
		a := &stats[i]
		if a.Impressions < minImpr {
			continue
		}
		switch s := score(*a); {
		case s >= 0.8*best:
			a.Verdict = "winner"
		case s < 0.5*best:
			a.Verdict = "loser"
		}
	}
}
