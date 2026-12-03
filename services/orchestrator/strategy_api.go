package main

import (
	"encoding/json"
	"net/http"
)

// getStrategy: configuración del Estratega, rendimiento por mercado, decisiones e investigación.
func (a *API) getStrategy(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	cfg, err := a.store.Strategy(ctx, id)
	if err != nil {
		storeErr(w, err)
		return
	}
	rows, err := a.store.TenantMarket(ctx, id)
	if err != nil {
		storeErr(w, err)
		return
	}
	events, _ := a.store.StrategyEvents(ctx, id)
	out := map[string]any{"config": cfg, "market": MarketSummary(rows), "decisions": events, "research": nil, "research_ready": nil}
	if res, err := a.store.LatestResearch(ctx, id, false); err == nil {
		out["research"] = res
		if res.Status != "ready" {
			if ready, err := a.store.LatestResearch(ctx, id, true); err == nil {
				out["research_ready"] = ready
			}
		}
	}
	writeJSON(w, 200, out)
}

func (a *API) putStrategy(w http.ResponseWriter, r *http.Request) {
	var cfg StrategyConfig
	if !decode(w, r, &cfg) {
		return
	}
	if err := cfg.Validate(); err != nil {
		writeErr(w, 400, err)
		return
	}
	b, _ := json.Marshal(cfg)
	tag, err := a.store.db.Exec(r.Context(), `UPDATE tenants SET strategy=$2 WHERE id=$1`, r.PathValue("id"), b)
	if err != nil {
		storeErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		storeErr(w, ErrNotFound)
		return
	}
	writeJSON(w, 200, cfg)
}

// runStrategy: revisar ya las campañas del cliente (sin esperar al ciclo de 6 horas).
func (a *API) runStrategy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := a.store.GetTenant(r.Context(), id); err != nil {
		storeErr(w, err)
		return
	}
	problems := a.strategist.tick(r.Context(), id)
	if problems == nil {
		problems = []string{}
	}
	writeJSON(w, 200, map[string]any{"problems": problems})
}

func (a *API) startResearch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Competitors []string `json:"competitors"`
	}
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	cfg, err := a.store.Strategy(r.Context(), id)
	if err != nil {
		storeErr(w, err)
		return
	}
	cfg.Competitors = in.Competitors
	cfg.Validate()
	b, _ := json.Marshal(cfg)
	a.store.db.Exec(r.Context(), `UPDATE tenants SET strategy=$2 WHERE id=$1`, id, b)
	res, err := a.strategist.StartResearch(r.Context(), id, cfg.Competitors)
	if err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 202, res)
}
