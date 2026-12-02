package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// AutopilotConfig se guarda en tenants.autopilot.
type AutopilotConfig struct {
	Enabled     bool     `json:"enabled"`
	Brief       string   `json:"brief"`
	Countries   []string `json:"countries"`
	Platforms   []string `json:"platforms"`
	Language    string   `json:"language"`
	LandingURL  string   `json:"landing_url"`
	DailyBudget float64  `json:"daily_budget"`
	Currency    string   `json:"currency"`
	Variants    int      `json:"variants"`
	EveryDays   int      `json:"every_days"` // cada cuántos días se renuevan los creativos
	Activate    bool     `json:"activate"`   // activar anuncios al publicar
	Goal        string   `json:"goal"`       // clicks | leads | registrations | purchases
	VideoMode   string   `json:"video_mode"` // ai | mix (usar la biblioteca del cliente)
}

func (a *AutopilotConfig) Validate() error {
	var p []string
	if strings.TrimSpace(a.Brief) == "" {
		p = append(p, "brief")
	}
	if len(a.Countries) == 0 {
		p = append(p, "countries")
	}
	if !strings.HasPrefix(a.LandingURL, "https://") {
		p = append(p, "landing_url (https)")
	}
	if a.DailyBudget <= 0 {
		p = append(p, "daily_budget")
	}
	if len(p) > 0 {
		return fmt.Errorf("piloto automático: faltan o son inválidos: %s", strings.Join(p, ", "))
	}
	if len(a.Platforms) == 0 {
		a.Platforms = []string{"meta", "google"}
	}
	if a.Language == "" {
		a.Language = "es"
	}
	if a.Currency == "" {
		a.Currency = "USD"
	}
	a.Currency = strings.ToUpper(a.Currency)
	if a.Variants <= 0 {
		a.Variants = 3
	}
	a.Variants = min(a.Variants, 10)
	if a.EveryDays <= 0 {
		a.EveryDays = 7
	}
	a.Goal = goalOr(a.Goal)
	if a.VideoMode != "mix" {
		a.VideoMode = "ai"
	}
	for i := range a.Countries {
		a.Countries[i] = strings.ToUpper(strings.TrimSpace(a.Countries[i]))
	}
	return nil
}

// Autopilot crea, publica y renueva campañas por sí solo para cada operador con el piloto activo.
type Autopilot struct {
	store    *Store
	ctl      *AdsControl
	interval time.Duration
}

func (a *Autopilot) Run(ctx context.Context) {
	t := time.NewTicker(a.interval)
	defer t.Stop()
	a.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.tick(ctx)
		}
	}
}

func (a *Autopilot) tick(ctx context.Context) {
	rows, err := a.store.db.Query(ctx, `SELECT id, name, autopilot FROM tenants WHERE autopilot->>'enabled' = 'true'`)
	if err != nil {
		slog.Error("autopilot", "err", err)
		return
	}
	type t struct {
		id, name string
		cfg      AutopilotConfig
	}
	var tenants []t
	for rows.Next() {
		var x t
		var raw []byte
		if rows.Scan(&x.id, &x.name, &raw) == nil && json.Unmarshal(raw, &x.cfg) == nil {
			tenants = append(tenants, x)
		}
	}
	rows.Close()
	for _, x := range tenants {
		if err := a.handle(ctx, x.id, x.name, x.cfg); err != nil {
			slog.Warn("autopilot: operador", "tenant", x.id, "err", err)
		}
	}
}

func (a *Autopilot) handle(ctx context.Context, tenantID, tenantName string, cfg AutopilotConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	// Campañas del piloto, de la más nueva a la más vieja.
	rows, err := a.store.db.Query(ctx, `SELECT id, status, created_at FROM campaigns WHERE tenant_id=$1 AND source='autopilot' ORDER BY created_at DESC LIMIT 50`, tenantID)
	if err != nil {
		return err
	}
	type c struct {
		id, status string
		created    time.Time
	}
	var camps []c
	for rows.Next() {
		var x c
		if rows.Scan(&x.id, &x.status, &x.created) == nil {
			camps = append(camps, x)
		}
	}
	rows.Close()

	// 1. Si la campaña más nueva ya está publicada, retirar las anteriores (evita duplicar gasto).
	if len(camps) > 0 && camps[0].status == "live" {
		for _, old := range camps[1:] {
			if old.status != "live" {
				continue
			}
			if n, _ := a.ctl.ActiveAds(ctx, old.id); n == 0 {
				continue
			}
			camp, err := a.store.GetCampaign(ctx, old.id)
			if err != nil {
				continue
			}
			res := a.ctl.SetStatus(ctx, camp, "PAUSED")
			a.store.LogEvent(ctx, old.id, "autopilot_retired", map[string]any{"replaced_by": camps[0].id, "result": res})
		}
	}

	// 2. ¿Toca crear una nueva?
	if len(camps) > 0 {
		newest := camps[0]
		switch newest.status {
		case "queued", "generating", "rendering", "review", "approved", "publishing":
			return nil // hay una en curso
		case "rejected":
			// Compliance la bloqueó (licencia, certificación…): no reintentar en bucle; esperar el ciclo.
		}
		due := time.Since(newest.created) >= time.Duration(cfg.EveryDays)*24*time.Hour
		fatigued := newest.status == "live" && time.Since(newest.created) > 48*time.Hour && a.exhausted(ctx, newest.id)
		if !due && !fatigued {
			return nil
		}
		if fatigued && !due {
			a.store.LogEvent(ctx, newest.id, "autopilot_fatigue", map[string]string{"motivo": "el optimizador pausó casi todas las variantes"})
		}
	}

	// El pipeline añade solo los aprendizajes (ganadores/perdedores) del cliente.
	brief, _ := json.Marshal(map[string]any{
		"brief": cfg.Brief,
		"nota":  "Campaña del piloto automático: evoluciona lo que ya funciona y prueba 1 o 2 ángulos nuevos.",
	})
	// Solo plataformas cuya cuenta principal está sana: el piloto no publica en cuentas
	// deshabilitadas ni salta solo a otra cuenta (evita castigos por evasión).
	accts, _ := a.store.AdAccounts(ctx, tenantID)
	var platforms []string
	for _, pl := range cfg.Platforms {
		if _, err := pickAccount(accts, pl, nil); err == nil {
			platforms = append(platforms, pl)
		} else {
			slog.Warn("autopilot: plataforma omitida", "tenant", tenantName, "err", err)
		}
	}
	if len(platforms) == 0 {
		return fmt.Errorf("ninguna cuenta publicitaria sana para publicar; revisa Clientes → Cuentas")
	}
	camp := &Campaign{
		TenantID: tenantID, Name: fmt.Sprintf("Autopiloto · %s", time.Now().Format("2006-01-02")), Brief: brief,
		Countries: cfg.Countries, Platforms: platforms, Language: cfg.Language, LandingURL: cfg.LandingURL,
		DailyBudgetCents: int64(cfg.DailyBudget*100 + 0.5), Currency: cfg.Currency, Variants: cfg.Variants, AgeMin: 18,
		AutoPublish: true, ActivateOnPublish: cfg.Activate, Goal: cfg.Goal, CreativeMode: cfg.VideoMode,
	}
	if err := a.store.CreateCampaign(ctx, camp); err != nil {
		return err
	}
	a.store.db.Exec(ctx, `UPDATE campaigns SET source='autopilot' WHERE id=$1`, camp.ID)
	a.store.LogEvent(ctx, camp.ID, "autopilot_created", map[string]any{"tenant": tenantName})
	slog.Info("autopilot: campaña creada", "tenant", tenantName, "campaign", camp.ID)
	return nil
}

// exhausted: la campaña tenía varias variantes y el optimizador ya pausó todas menos una.
func (a *Autopilot) exhausted(ctx context.Context, campaignID string) bool {
	var total, active int
	a.store.db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status='active') FROM publications
		WHERE campaign_id=$1 AND creative_id IS NOT NULL`, campaignID).Scan(&total, &active)
	var pausedByOptimizer int
	a.store.db.QueryRow(ctx, `SELECT count(*) FROM events WHERE campaign_id=$1 AND kind='optimizer_paused'`, campaignID).Scan(&pausedByOptimizer)
	return total >= 2 && active <= 1 && pausedByOptimizer > 0
}
