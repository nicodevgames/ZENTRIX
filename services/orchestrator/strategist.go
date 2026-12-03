package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"
)

// StrategyConfig se guarda en tenants.strategy. Es lo que el Estratega puede hacer solo.
type StrategyConfig struct {
	AutoMarkets          bool     `json:"auto_markets"`           // quitar países que gastan sin resultados
	AutoBudget           bool     `json:"auto_budget"`            // subir/bajar presupuesto según el costo por resultado
	TargetCPR            float64  `json:"target_cpr"`             // costo objetivo por resultado (moneda de la campaña)
	MaxDailyBudget       float64  `json:"max_daily_budget"`       // tope de presupuesto diario por campaña
	Remarketing          bool     `json:"remarketing"`            // crear campañas a quien ya vio los videos
	RemarketingPct       int      `json:"remarketing_pct"`        // % del presupuesto de la campaña de origen
	RemarketingAfterDays int      `json:"remarketing_after_days"` // días de datos antes de crearla
	AutoResearchDays     int      `json:"auto_research_days"`     // cada cuántos días reinvestigar (0 = solo manual)
	Competitors          []string `json:"competitors"`            // competidores conocidos (nombres o webs)
}

// DefaultStrategy: lo que se aplica si el cliente nunca configuró nada. Solo lo que ahorra
// dinero va activado; subir presupuesto exige poner un objetivo y un tope.
func DefaultStrategy() StrategyConfig {
	return StrategyConfig{AutoMarkets: true, Remarketing: true, RemarketingPct: 20, RemarketingAfterDays: 3}
}

func (s *StrategyConfig) Validate() error {
	if s.AutoBudget && (s.TargetCPR <= 0 || s.MaxDailyBudget <= 0) {
		return errors.New("para el presupuesto automático indica el costo objetivo por resultado y el presupuesto diario máximo")
	}
	if s.RemarketingPct <= 0 {
		s.RemarketingPct = 20
	}
	s.RemarketingPct = min(max(s.RemarketingPct, 5), 60)
	if s.RemarketingAfterDays <= 0 {
		s.RemarketingAfterDays = 3
	}
	s.AutoResearchDays = min(max(s.AutoResearchDays, 0), 90)
	var comps []string
	for _, c := range s.Competitors {
		if c = strings.TrimSpace(c); c != "" && len(comps) < 15 {
			comps = append(comps, c)
		}
	}
	s.Competitors = comps
	return nil
}

func (s *Store) Strategy(ctx context.Context, tenantID string) (StrategyConfig, error) {
	var raw []byte
	if err := s.db.QueryRow(ctx, `SELECT strategy FROM tenants WHERE id=$1`, tenantID).Scan(&raw); err != nil {
		return StrategyConfig{}, ErrNotFound
	}
	if len(raw) == 0 || string(raw) == "{}" {
		return DefaultStrategy(), nil
	}
	cfg := DefaultStrategy()
	json.Unmarshal(raw, &cfg)
	return cfg, nil
}

// ---------- datos de mercado ----------

type MarketRow struct {
	Dimension   string  `json:"dimension"` // country | age | placement
	Key         string  `json:"key"`
	Impressions int64   `json:"impressions"`
	Clicks      int64   `json:"clicks"`
	SpendMicros int64   `json:"spend_micros"`
	Conversions float64 `json:"conversions"`
}

func (s *Store) SaveMarketStats(ctx context.Context, campaignID, platform string, rows []MarketRow) {
	for _, r := range rows {
		s.db.Exec(ctx, `INSERT INTO market_stats(campaign_id, platform, dimension, key, impressions, clicks, spend_micros, conversions, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now())
			ON CONFLICT (campaign_id, platform, dimension, key) DO UPDATE SET impressions=EXCLUDED.impressions, clicks=EXCLUDED.clicks,
				spend_micros=EXCLUDED.spend_micros, conversions=EXCLUDED.conversions, updated_at=now()`,
			campaignID, platform, r.Dimension, r.Key, r.Impressions, r.Clicks, r.SpendMicros, r.Conversions)
	}
}

// TenantMarket suma el rendimiento por país, edad y ubicación de las campañas recientes del cliente.
func (s *Store) TenantMarket(ctx context.Context, tenantID string) ([]MarketRow, error) {
	rows, err := s.db.Query(ctx, `SELECT m.dimension, m.key, sum(m.impressions), sum(m.clicks), sum(m.spend_micros), sum(m.conversions)
		FROM market_stats m JOIN campaigns c ON c.id=m.campaign_id
		WHERE c.tenant_id=$1 AND m.updated_at > now() - interval '30 days'
		GROUP BY m.dimension, m.key ORDER BY m.dimension, sum(m.spend_micros) DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MarketRow{}
	for rows.Next() {
		var r MarketRow
		if rows.Scan(&r.Dimension, &r.Key, &r.Impressions, &r.Clicks, &r.SpendMicros, &r.Conversions) == nil {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

func (s *Store) lastEventAt(ctx context.Context, campaignID, kind string) time.Time {
	var t *time.Time
	s.db.QueryRow(ctx, `SELECT max(created_at) FROM events WHERE campaign_id=$1 AND kind=$2`, campaignID, kind).Scan(&t)
	if t == nil {
		return time.Time{}
	}
	return *t
}

// StrategyEvents: decisiones del Estratega en las campañas del cliente (últimos 60 días).
func (s *Store) StrategyEvents(ctx context.Context, tenantID string) ([]map[string]any, error) {
	rows, err := s.db.Query(ctx, `SELECT e.kind, e.data, e.created_at, c.id, c.name FROM events e JOIN campaigns c ON c.id=e.campaign_id
		WHERE c.tenant_id=$1 AND e.created_at > now() - interval '60 days'
		  AND (e.kind LIKE 'strategist_%' OR e.kind LIKE 'remarketing_%' OR e.kind IN ('optimizer_paused','autopilot_created','autopilot_retired','autopilot_fatigue'))
		ORDER BY e.created_at DESC LIMIT 100`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var kind, cid, cname string
		var data json.RawMessage
		var at time.Time
		if rows.Scan(&kind, &data, &at, &cid, &cname) == nil {
			out = append(out, map[string]any{"kind": kind, "data": data, "created_at": at, "campaign_id": cid, "campaign_name": cname})
		}
	}
	return out, rows.Err()
}

// ---------- decisiones (funciones puras, probadas en strategist_test.go) ----------

func resultsOf(r MarketRow, useConv bool) float64 {
	if useConv {
		return r.Conversions
	}
	return float64(r.Clicks)
}

// PickMarketCuts decide qué países quitar: los que ya gastaron lo suficiente para juzgarlos y
// no traen resultados o los traen a más del doble del costo del mejor país. Nunca deja la
// campaña sin países ni decide si todavía no hay ningún resultado.
func PickMarketCuts(rows []MarketRow, countries []string, minSpendMicros int64) map[string]string {
	in := map[string]bool{}
	for _, c := range countries {
		in[c] = true
	}
	var cs []MarketRow
	useConv := false
	for _, r := range rows {
		if r.Dimension == "country" && in[r.Key] {
			cs = append(cs, r)
			if r.Conversions > 0 {
				useConv = true
			}
		}
	}
	var spend int64
	var res float64
	for _, r := range cs {
		spend += r.SpendMicros
		res += resultsOf(r, useConv)
	}
	if res == 0 || len(countries) < 2 {
		return nil
	}
	campCPR := float64(spend) / res
	threshold := max(float64(minSpendMicros), 3*campCPR)
	best := math.Inf(1)
	for _, r := range cs {
		if float64(r.SpendMicros) >= threshold {
			if n := resultsOf(r, useConv); n > 0 {
				best = min(best, float64(r.SpendMicros)/n)
			}
		}
	}
	cuts := map[string]string{}
	for _, r := range cs {
		if float64(r.SpendMicros) < threshold {
			continue
		}
		n := resultsOf(r, useConv)
		switch {
		case n == 0:
			cuts[r.Key] = fmt.Sprintf("gastó %.2f sin resultados", float64(r.SpendMicros)/1e6)
		case !math.IsInf(best, 1) && float64(r.SpendMicros)/n > 2*best:
			cuts[r.Key] = fmt.Sprintf("costo por resultado %.2f frente a %.2f del mejor país", float64(r.SpendMicros)/n/1e6, best/1e6)
		}
	}
	if len(cuts) >= len(countries) {
		return nil
	}
	return cuts
}

// BudgetDecision sube el presupuesto 20 % si el costo por resultado está dentro del objetivo
// (hasta el tope) y lo baja 20 % si se pasa de 1,5× el objetivo. Pasos de 20 %: Meta no reinicia
// el aprendizaje con cambios pequeños.
func BudgetDecision(spendMicros int64, results float64, budgetCents int64, target, maxBudget float64) (int64, string) {
	spend := float64(spendMicros) / 1e6
	if budgetCents <= 0 || target <= 0 || spend < 2*float64(budgetCents)/100 {
		return budgetCents, ""
	}
	maxCents := int64(maxBudget * 100)
	if results > 0 && spend/results <= target {
		n := min(int64(float64(budgetCents)*1.2), maxCents)
		if n > budgetCents {
			return n, fmt.Sprintf("costo por resultado %.2f dentro del objetivo %.2f", spend/results, target)
		}
		return budgetCents, ""
	}
	if (results == 0 && spend >= 3*target) || (results > 0 && spend/results > 1.5*target) {
		n := max(int64(float64(budgetCents)*0.8), 100)
		if n < budgetCents {
			cpr := "sin resultados"
			if results > 0 {
				cpr = fmt.Sprintf("costo por resultado %.2f", spend/results)
			}
			return n, fmt.Sprintf("%s, por encima del objetivo %.2f", cpr, target)
		}
	}
	return budgetCents, ""
}

// ---------- el Estratega ----------

// Strategist revisa cada pocas horas las campañas publicadas: guarda el rendimiento por país,
// edad y ubicación, quita mercados que pierden dinero, ajusta el presupuesto, crea campañas de
// remarketing y mantiene al día la investigación de competencia.
type Strategist struct {
	store    *Store
	svc      *Services
	sealer   *Sealer
	pipe     *Pipeline
	ctl      *AdsControl
	interval time.Duration
}

func (st *Strategist) Run(ctx context.Context) {
	t := time.NewTicker(st.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			st.tick(ctx, "")
		}
	}
}

// tick revisa todas las campañas publicadas (o solo las de un cliente).
func (st *Strategist) tick(ctx context.Context, tenantID string) []string {
	camps, err := st.store.CampaignsByStatus(ctx, "live")
	if err != nil {
		slog.Error("estratega", "err", err)
		return []string{err.Error()}
	}
	var problems []string
	tenants := map[string]bool{}
	for _, c := range camps {
		if tenantID != "" && c.TenantID != tenantID {
			continue
		}
		tenants[c.TenantID] = true
		if err := st.campaign(ctx, c); err != nil {
			slog.Warn("estratega: campaña", "campaign", c.ID, "err", err)
			problems = append(problems, fmt.Sprintf("%s: %v", c.Name, err))
		}
	}
	if tenantID != "" {
		tenants[tenantID] = true
	}
	for tid := range tenants {
		st.autoResearch(ctx, tid)
	}
	return problems
}

type metaPub struct {
	acct     *AdAccount
	sandbox  bool
	adsets   []string
	videoIDs []string
}

func (st *Strategist) metaPublication(ctx context.Context, c *Campaign) (*metaPub, error) {
	pubs, err := st.store.Publications(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	accts, err := st.store.AdAccounts(ctx, c.TenantID)
	if err != nil {
		return nil, err
	}
	mp := &metaPub{}
	seen := map[string]bool{}
	for _, p := range pubs {
		if p.Platform != "meta" {
			continue
		}
		var ids map[string]string
		json.Unmarshal(p.ExternalIDs, &ids)
		if mp.acct == nil {
			mp.acct = accountForPub(accts, p)
			mp.sandbox = ids["_sandbox"] == "1"
		}
		if s := ids["adset_id"]; s != "" && !seen[s] {
			seen[s] = true
			mp.adsets = append(mp.adsets, s)
		}
		if v := ids["video_id"]; v != "" && p.CreativeID != nil {
			mp.videoIDs = append(mp.videoIDs, v)
		}
	}
	if mp.acct == nil || len(mp.adsets) == 0 {
		return nil, nil
	}
	return mp, nil
}

func (st *Strategist) campaign(ctx context.Context, c *Campaign) error {
	// Un remarketing no sigue gastando si su campaña de origen ya no tiene anuncios activos.
	if c.Source == "remarketing" && c.ParentID != nil {
		if n, err := st.ctl.ActiveAds(ctx, *c.ParentID); err == nil && n == 0 {
			if m, _ := st.ctl.ActiveAds(ctx, c.ID); m > 0 {
				res := st.ctl.SetStatus(ctx, c, "PAUSED")
				st.store.LogEvent(ctx, c.ID, "remarketing_paused", map[string]any{"motivo": "la campaña de origen está pausada", "result": res})
				return nil
			}
		}
	}
	mp, err := st.metaPublication(ctx, c)
	if err != nil || mp == nil {
		return err
	}
	if blocked(mp.acct.Health) {
		return nil // con la cuenta bloqueada no se toca nada
	}
	url, ok := st.svc.AdsURL(mp.sandbox, "meta")
	if !ok {
		return nil
	}
	creds, err := st.sealer.Open(mp.acct.CredentialsEnc)
	if err != nil {
		return err
	}
	ref := AccountRef{ExternalID: mp.acct.ExternalID, Config: mp.acct.Config}
	cfg, err := st.store.Strategy(ctx, c.TenantID)
	if err != nil {
		return err
	}

	// 1. Rendimiento por país, edad y ubicación.
	var bd struct {
		Rows []MarketRow `json:"rows"`
	}
	if err := st.svc.post(ctx, url+"/v1/breakdown", 3*time.Minute, map[string]any{
		"credentials": json.RawMessage(creds), "account": ref, "adset_ids": mp.adsets, "date_preset": "last_7d", "countries": c.Countries,
	}, &bd); err != nil {
		return fmt.Errorf("desglose: %w", err)
	}
	st.store.SaveMarketStats(ctx, c.ID, "meta", bd.Rows)

	var spend int64
	var clicks int64
	var conv float64
	for _, r := range bd.Rows {
		if r.Dimension == "country" {
			spend += r.SpendMicros
			clicks += r.Clicks
			conv += r.Conversions
		}
	}
	results := float64(clicks)
	if conv > 0 || goalOr(c.Goal) != "clicks" {
		results = conv
	}

	// 2. Mercados: quitar países que gastan sin traer resultados.
	regional := false
	for _, cc := range c.Countries {
		regional = regional || strings.Contains(cc, "-")
	}
	if cfg.AutoMarkets && !regional && len(c.Countries) >= 2 && time.Since(st.store.lastEventAt(ctx, c.ID, "strategist_markets")) > 72*time.Hour {
		if cuts := PickMarketCuts(bd.Rows, c.Countries, 5_000_000); len(cuts) > 0 {
			var keep, removed []string
			for _, cc := range c.Countries {
				if _, cut := cuts[cc]; cut {
					removed = append(removed, cc)
				} else {
					keep = append(keep, cc)
				}
			}
			for _, sid := range mp.adsets {
				if err := st.svc.post(ctx, url+"/v1/adset/update", 2*time.Minute, map[string]any{
					"credentials": json.RawMessage(creds), "account": ref, "adset_id": sid, "countries": keep,
				}, nil); err != nil {
					return fmt.Errorf("quitar países: %w", err)
				}
			}
			st.store.db.Exec(ctx, `UPDATE campaigns SET countries=$2, updated_at=now() WHERE id=$1`, c.ID, keep)
			st.store.LogEvent(ctx, c.ID, "strategist_markets", map[string]any{"removed": removed, "kept": keep, "reasons": cuts})
			c.Countries = keep
		}
	}

	// 3. Presupuesto: más dinero a lo que rinde, menos a lo que no (siempre con tope).
	if cfg.AutoBudget && len(mp.adsets) == 1 && time.Since(st.store.lastEventAt(ctx, c.ID, "strategist_budget")) > 72*time.Hour {
		if n, why := BudgetDecision(spend, results, c.DailyBudgetCents, cfg.TargetCPR, cfg.MaxDailyBudget); n != c.DailyBudgetCents {
			if err := st.svc.post(ctx, url+"/v1/adset/update", 2*time.Minute, map[string]any{
				"credentials": json.RawMessage(creds), "account": ref, "adset_id": mp.adsets[0], "daily_budget_cents": n,
			}, nil); err != nil {
				return fmt.Errorf("presupuesto: %w", err)
			}
			st.store.db.Exec(ctx, `UPDATE campaigns SET daily_budget_cents=$2, updated_at=now() WHERE id=$1`, c.ID, n)
			st.store.LogEvent(ctx, c.ID, "strategist_budget", map[string]any{"from": float64(c.DailyBudgetCents) / 100, "to": float64(n) / 100, "currency": c.Currency, "reason": why})
		}
	}

	// 4. Remarketing: una campaña aparte para quien ya vio los videos o interactuó con la marca.
	if cfg.Remarketing && c.Source != "remarketing" && time.Since(c.CreatedAt) >= time.Duration(cfg.RemarketingAfterDays)*24*time.Hour {
		st.remarketing(ctx, c, cfg, mp, url, creds, ref)
	}
	return nil
}

func (st *Strategist) remarketing(ctx context.Context, c *Campaign, cfg StrategyConfig, mp *metaPub, url string, creds []byte, ref AccountRef) {
	var children int
	st.store.db.QueryRow(ctx, `SELECT count(*) FROM campaigns WHERE parent_id=$1 AND source='remarketing'`, c.ID).Scan(&children)
	if children > 0 || time.Since(st.store.lastEventAt(ctx, c.ID, "remarketing_failed")) < 24*time.Hour {
		return
	}
	if n, err := st.ctl.ActiveAds(ctx, c.ID); err != nil || n == 0 {
		return // la campaña de origen no está corriendo: no tiene sentido hacer remarketing
	}
	var aud struct {
		Audiences []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"audiences"`
		Warnings []string `json:"warnings"`
	}
	if err := st.svc.post(ctx, url+"/v1/audiences", 3*time.Minute, map[string]any{
		"credentials": json.RawMessage(creds), "account": ref, "name": "ZENTRIX · " + c.Name, "video_ids": mp.videoIDs, "retention_days": 30,
	}, &aud); err != nil || len(aud.Audiences) == 0 {
		detail := aud.Warnings
		if err != nil {
			detail = append(detail, err.Error())
		}
		st.store.LogEvent(ctx, c.ID, "remarketing_failed", map[string]any{"detail": detail})
		return
	}
	var ids, kinds []string
	for _, a := range aud.Audiences {
		ids = append(ids, a.ID)
		kinds = append(kinds, a.Kind)
	}
	var orig any
	json.Unmarshal(c.Brief, &orig)
	brief, _ := json.Marshal(map[string]any{
		"brief": orig,
		"nota": "REMARKETING: estos anuncios solo los ve gente que YA vio nuestros videos o interactuó con la marca. " +
			"No presentes la marca desde cero: mensaje de cierre. Usa prueba social, resuelve objeciones (precio, tiempo de " +
			"puesta en marcha, soporte), muestra un beneficio concreto y pide la acción directa (demo, registro o contacto).",
	})
	budget := max(c.DailyBudgetCents*int64(cfg.RemarketingPct)/100, 100)
	acctID := mp.acct.ID
	parent := c.ID
	child := &Campaign{
		TenantID: c.TenantID, Name: "Remarketing · " + c.Name, Brief: brief, Countries: c.Countries, Platforms: []string{"meta"},
		Language: c.Language, LandingURL: c.LandingURL, DailyBudgetCents: budget, Currency: c.Currency, Variants: min(max(c.Variants, 2), 3),
		AgeMin: c.AgeMin, AutoPublish: c.AutoPublish, ActivateOnPublish: c.ActivateOnPublish, Goal: c.Goal, CreativeMode: c.CreativeMode,
		OwnAssets: c.OwnAssets, AdAccountIDs: map[string]string{"meta": acctID}, Audience: CampaignAudience{CustomAudiences: ids},
		ParentID: &parent, Source: "remarketing",
	}
	if err := st.store.CreateCampaign(ctx, child); err != nil {
		st.store.LogEvent(ctx, c.ID, "remarketing_failed", map[string]any{"detail": []string{err.Error()}})
		return
	}
	st.store.LogEvent(ctx, c.ID, "remarketing_created", map[string]any{"campaign_id": child.ID, "audiences": kinds, "daily_budget": float64(budget) / 100, "warnings": aud.Warnings})
	st.store.LogEvent(ctx, child.ID, "remarketing_created", map[string]any{"parent": c.Name, "audiences": kinds})
	slog.Info("estratega: remarketing creado", "parent", c.ID, "campaign", child.ID)
}

// ---------- investigación de competencia ----------

type ResearchRow struct {
	ID         string          `json:"id"`
	Status     string          `json:"status"`
	Input      json.RawMessage `json:"input"`
	Result     json.RawMessage `json:"result"`
	Error      string          `json:"error"`
	CreatedAt  time.Time       `json:"created_at"`
	FinishedAt *time.Time      `json:"finished_at"`
}

func (s *Store) LatestResearch(ctx context.Context, tenantID string, readyOnly bool) (*ResearchRow, error) {
	q := `SELECT id, status, input, result, error, created_at, finished_at FROM research WHERE tenant_id=$1`
	if readyOnly {
		q += ` AND status='ready'`
	}
	r := &ResearchRow{}
	err := s.db.QueryRow(ctx, q+` ORDER BY created_at DESC LIMIT 1`, tenantID).Scan(&r.ID, &r.Status, &r.Input, &r.Result, &r.Error, &r.CreatedAt, &r.FinishedAt)
	if err != nil {
		return nil, ErrNotFound
	}
	return r, nil
}

// StartResearch lanza la investigación en segundo plano (tarda unos minutos).
func (st *Strategist) StartResearch(ctx context.Context, tenantID string, competitors []string) (*ResearchRow, error) {
	if r, err := st.store.LatestResearch(ctx, tenantID, false); err == nil && r.Status == "running" && time.Since(r.CreatedAt) < 30*time.Minute {
		return r, nil
	}
	tenant, err := st.store.GetTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	key := st.pipe.setting(ctx, SettingAnthropicKey)
	in := map[string]any{"kind": tenant.Kind, "brand": tenant.Brand, "competitors": competitors, "language": "es"}
	// Brief, web y países: los del piloto automático o los de la campaña más reciente.
	var ap AutopilotConfig
	var raw []byte
	st.store.db.QueryRow(ctx, `SELECT autopilot FROM tenants WHERE id=$1`, tenantID).Scan(&raw)
	json.Unmarshal(raw, &ap)
	in["brief"], in["landing_url"], in["countries"] = ap.Brief, ap.LandingURL, ap.Countries
	if ap.Brief == "" {
		camps, _ := st.store.ListCampaigns(ctx, tenantID)
		for _, c := range camps {
			if c.Source != "remarketing" {
				in["brief"], in["landing_url"], in["countries"] = briefText(c.Brief), c.LandingURL, c.Countries
				break
			}
		}
	}
	// Go serializa slices/mapas nil como null y el servicio espera listas/objetos.
	for _, k := range []string{"competitors", "countries"} {
		if v, ok := in[k].([]string); !ok || v == nil {
			in[k] = []string{}
		}
	}
	if b, err := json.Marshal(in["brand"]); err != nil || string(b) == "null" {
		in["brand"] = map[string]any{}
	}
	inJSON, _ := json.Marshal(in)
	row := &ResearchRow{Status: "running", Input: inJSON}
	if err := st.store.db.QueryRow(ctx, `INSERT INTO research(tenant_id, input) VALUES ($1,$2) RETURNING id, created_at`, tenantID, inJSON).Scan(&row.ID, &row.CreatedAt); err != nil {
		return nil, err
	}
	in["anthropic_api_key"] = key
	go func() {
		bg := context.WithoutCancel(ctx)
		var out json.RawMessage
		if err := st.svc.post(bg, st.svc.CreativeAI+"/v1/research", 25*time.Minute, in, &out); err != nil {
			st.store.db.Exec(bg, `UPDATE research SET status='failed', error=$2, finished_at=now() WHERE id=$1`, row.ID, serviceErr(err))
			slog.Warn("investigación falló", "tenant", tenantID, "err", err)
			return
		}
		st.store.db.Exec(bg, `UPDATE research SET status='ready', result=$2, finished_at=now() WHERE id=$1`, row.ID, out)
		slog.Info("investigación lista", "tenant", tenantID)
	}()
	return row, nil
}

func (st *Strategist) autoResearch(ctx context.Context, tenantID string) {
	cfg, err := st.store.Strategy(ctx, tenantID)
	if err != nil || cfg.AutoResearchDays <= 0 {
		return
	}
	if r, err := st.store.LatestResearch(ctx, tenantID, false); err == nil && time.Since(r.CreatedAt) < time.Duration(cfg.AutoResearchDays)*24*time.Hour {
		return
	}
	if _, err := st.StartResearch(ctx, tenantID, cfg.Competitors); err != nil {
		slog.Warn("investigación automática", "tenant", tenantID, "err", err)
	}
}

// researchBrief resume la última investigación para los guiones (ángulos, qué evitar, perfiles).
func researchBrief(raw json.RawMessage) string {
	var r struct {
		Summary  string   `json:"summary"`
		Audience []string `json:"audience"`
		Angles   []struct {
			Angle, Why, Hook, Headline string
		} `json:"angles"`
		Competitors []struct {
			Name       string   `json:"name"`
			Weaknesses []string `json:"weaknesses"`
		} `json:"competitors"`
		Avoid []string `json:"avoid"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Summary == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("Resumen: " + r.Summary + "\n")
	if len(r.Audience) > 0 {
		b.WriteString("Cliente ideal: " + strings.Join(r.Audience[:min(len(r.Audience), 4)], " | ") + "\n")
	}
	for i, a := range r.Angles {
		if i == 8 {
			break
		}
		fmt.Fprintf(&b, "- Ángulo recomendado «%s»: %s (gancho: %s)\n", a.Angle, a.Why, a.Hook)
	}
	var weak []string
	for _, c := range r.Competitors {
		for _, w := range c.Weaknesses {
			if len(weak) < 6 {
				weak = append(weak, c.Name+": "+w)
			}
		}
	}
	if len(weak) > 0 {
		b.WriteString("Debilidades de la competencia que podemos aprovechar: " + strings.Join(weak, "; ") + "\n")
	}
	if len(r.Avoid) > 0 {
		b.WriteString("Evitar: " + strings.Join(r.Avoid[:min(len(r.Avoid), 6)], "; ") + "\n")
	}
	return truncate(b.String(), 3500)
}

// MarketSummary arma el informe del panel: totales, mejores y peores segmentos por dimensión.
func MarketSummary(rows []MarketRow) map[string]any {
	useConv := false
	for _, r := range rows {
		if r.Conversions > 0 {
			useConv = true
		}
	}
	byDim := map[string][]map[string]any{}
	for _, r := range rows {
		res := resultsOf(r, useConv)
		cpr := 0.0
		if res > 0 {
			cpr = float64(r.SpendMicros) / 1e6 / res
		}
		ctr := 0.0
		if r.Impressions > 0 {
			ctr = float64(r.Clicks) / float64(r.Impressions)
		}
		byDim[r.Dimension] = append(byDim[r.Dimension], map[string]any{
			"key": r.Key, "impressions": r.Impressions, "clicks": r.Clicks, "spend": float64(r.SpendMicros) / 1e6,
			"conversions": r.Conversions, "results": res, "cpr": cpr, "ctr": ctr,
		})
	}
	for _, list := range byDim {
		sort.SliceStable(list, func(i, j int) bool { return list[i]["spend"].(float64) > list[j]["spend"].(float64) })
	}
	return map[string]any{"by_dimension": byDim, "result_kind": map[bool]string{true: "conversiones", false: "clics"}[useConv]}
}

// briefText saca el texto del brief, que puede ser texto, {"brief": ...} o anidado (remarketing).
func briefText(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	for i := 0; i < 4; i++ {
		m, ok := v.(map[string]any)
		if !ok || m["brief"] == nil {
			break
		}
		v = m["brief"]
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// serviceErr quita la URL interna del mensaje de error de un microservicio.
func serviceErr(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, " -> HTTP "); i >= 0 {
		if j := strings.Index(msg[i:], ": "); j >= 0 {
			return msg[i+j+2:]
		}
	}
	return msg
}
