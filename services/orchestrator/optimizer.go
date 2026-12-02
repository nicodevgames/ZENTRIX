package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

// Optimizer lee métricas de las plataformas y pausa las variantes que rinden mal,
// concentrando el presupuesto en las ganadoras.
type Optimizer struct {
	store          *Store
	svc            *Services
	sealer         *Sealer
	interval       time.Duration
	minImpressions int64
	ratio          float64 // pausar si score < ratio * mejor score
}

func (o *Optimizer) Run(ctx context.Context) {
	t := time.NewTicker(o.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			o.tick(ctx)
		}
	}
}

func (o *Optimizer) tick(ctx context.Context) {
	camps, err := o.store.CampaignsByStatus(ctx, "live")
	if err != nil {
		slog.Error("optimizer", "err", err)
		return
	}
	for _, c := range camps {
		if err := o.optimize(ctx, c); err != nil {
			slog.Warn("optimizer: campaña", "campaign", c.ID, "err", err)
		}
	}
}

func (o *Optimizer) optimize(ctx context.Context, c *Campaign) error {
	pubs, err := o.store.Publications(ctx, c.ID)
	if err != nil {
		return err
	}
	accts, err := o.store.AdAccounts(ctx, c.TenantID)
	if err != nil {
		return err
	}
	byAccount := map[string][]Publication{}
	acctByID := map[string]*AdAccount{}
	for _, p := range pubs {
		if p.CreativeID == nil {
			continue
		}
		if a := accountForPub(accts, p); a != nil {
			byAccount[a.ID] = append(byAccount[a.ID], p)
			acctByID[a.ID] = a
		}
	}
	for accID, ps := range byAccount {
		acct := acctByID[accID]
		platform := acct.Platform
		url, ok := o.svc.AdsURL(isSandboxPub(ps[0].ExternalIDs), platform)
		if !ok {
			continue
		}
		creds, err := o.sealer.Open(acct.CredentialsEnc)
		if err != nil {
			return err
		}
		ref := AccountRef{ExternalID: acct.ExternalID, Config: acct.Config}
		refs := make([]AdRef, 0, len(ps))
		pubByCreative := map[string]Publication{}
		for _, p := range ps {
			var ids map[string]string
			json.Unmarshal(p.ExternalIDs, &ids)
			refs = append(refs, AdRef{CreativeID: *p.CreativeID, ExternalIDs: ids})
			pubByCreative[*p.CreativeID] = p
		}
		var ins InsightsResponse
		if err := o.svc.post(ctx, url+"/v1/insights", 2*time.Minute, InsightsRequest{Credentials: creds, Account: ref, Ads: refs, DatePreset: "last_7d"}, &ins); err != nil {
			return err
		}
		active := map[string]bool{}
		for cid, p := range pubByCreative {
			m, _ := json.Marshal(ins.Metrics[cid])
			o.store.UpdatePublication(ctx, p.ID, p.Status, m)
			active[cid] = p.Status == "active"
		}

		losers := PickLosers(ins.Metrics, active, o.minImpressions, o.ratio)
		if len(losers) == 0 {
			continue
		}
		var pause []AdRef
		for _, r := range refs {
			for _, l := range losers {
				if r.CreativeID == l {
					pause = append(pause, r)
				}
			}
		}
		if err := o.svc.post(ctx, url+"/v1/status", 2*time.Minute, StatusRequest{Credentials: creds, Account: ref, Ads: pause, Status: "PAUSED"}, nil); err != nil {
			return err
		}
		for _, l := range losers {
			o.store.UpdatePublication(ctx, pubByCreative[l].ID, "paused", nil)
		}
		o.store.LogEvent(ctx, c.ID, "optimizer_paused", map[string]any{"platform": platform, "creatives": losers})
	}
	return nil
}

// Score: si hay conversiones usa conversiones por cada 1000 impresiones; si no, CTR.
func score(m AdMetrics, useConv bool) float64 {
	if m.Impressions == 0 {
		return 0
	}
	if useConv {
		return m.Conversions * 1000 / float64(m.Impressions)
	}
	return float64(m.Clicks) / float64(m.Impressions)
}

// PickLosers devuelve las variantes activas con suficiente volumen cuyo rendimiento es
// menor a ratio × la mejor. Nunca pausa todas: siempre queda al menos una activa.
func PickLosers(metrics map[string]AdMetrics, active map[string]bool, minImpr int64, ratio float64) []string {
	useConv := false
	for id, m := range metrics {
		if active[id] && m.Conversions > 0 {
			useConv = true
		}
	}
	best := 0.0
	eligible := 0
	activeCount := 0
	for id, m := range metrics {
		if !active[id] {
			continue
		}
		activeCount++
		if m.Impressions >= minImpr {
			eligible++
			if s := score(m, useConv); s > best {
				best = s
			}
		}
	}
	if eligible < 2 || best == 0 {
		return nil
	}
	var losers []string
	for id, m := range metrics {
		if active[id] && m.Impressions >= minImpr && score(m, useConv) < ratio*best {
			losers = append(losers, id)
		}
	}
	if len(losers) >= activeCount {
		return nil
	}
	return losers
}
