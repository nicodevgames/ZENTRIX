package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

// ---------- elección de cuenta ----------

var healthLabel = map[string]string{
	"active": "activa", "disabled": "deshabilitada", "payment": "con pago pendiente",
	"review": "en revisión", "closed": "cerrada", "error": "sin acceso", "unknown": "sin verificar",
}

// blocked: estados en los que no se debe publicar en la cuenta.
func blocked(health string) bool {
	return health == "disabled" || health == "payment" || health == "closed"
}

// pickAccount elige la cuenta de una plataforma para una campaña: la que eligió el usuario,
// o la principal. Nunca salta sola a otra cuenta si la elegida está deshabilitada: mover anuncios
// a otra cuenta tras una sanción es "evasión" para Meta/Google y pone en riesgo todo el portafolio.
func pickAccount(accts []AdAccount, platform string, chosen map[string]string) (*AdAccount, error) {
	var def, first *AdAccount
	for i := range accts {
		a := &accts[i]
		if a.Platform != platform {
			continue
		}
		if chosen != nil && chosen[platform] == a.ID {
			return checkHealth(a)
		}
		if first == nil {
			first = a
		}
		if a.IsDefault && def == nil {
			def = a
		}
	}
	if def == nil {
		def = first
	}
	if def == nil {
		return nil, fmt.Errorf("%s: el cliente no tiene cuenta conectada", platformName(platform))
	}
	return checkHealth(def)
}

func checkHealth(a *AdAccount) (*AdAccount, error) {
	if blocked(a.Health) {
		return nil, fmt.Errorf("%s: la cuenta %s está %s (%s). No se publica en ella; resuelve el problema con %s o elige explícitamente otra cuenta del cliente en la campaña",
			platformName(a.Platform), accountName(a), healthLabel[a.Health], a.HealthDetail, platformName(a.Platform))
	}
	return a, nil
}

// accountForPub: cuenta con la que se publicó un anuncio (publicaciones antiguas: la principal).
func accountForPub(accts []AdAccount, p Publication) *AdAccount {
	if p.AdAccountID != nil {
		for i := range accts {
			if accts[i].ID == *p.AdAccountID {
				return &accts[i]
			}
		}
		return nil
	}
	var first *AdAccount
	for i := range accts {
		if accts[i].Platform == p.Platform {
			if accts[i].IsDefault {
				return &accts[i]
			}
			if first == nil {
				first = &accts[i]
			}
		}
	}
	return first
}

func platformName(p string) string {
	if p == "google" {
		return "Google Ads"
	}
	return "Meta"
}

func accountName(a *AdAccount) string {
	if a.Label != "" {
		return fmt.Sprintf("«%s» (%s)", a.Label, a.ExternalID)
	}
	var cfg map[string]any
	json.Unmarshal(a.Config, &cfg)
	if n, _ := cfg["account_name"].(string); n != "" {
		return fmt.Sprintf("«%s» (%s)", n, a.ExternalID)
	}
	return a.ExternalID
}

// ---------- monitor de salud ----------

// HealthMonitor revisa periódicamente el estado de cada cuenta en Meta / Google.
type HealthMonitor struct {
	store    *Store
	svc      *Services
	sealer   *Sealer
	interval time.Duration
}

type accountStatusResp struct {
	Status string `json:"status"`
	Detail string `json:"detail"`
	Name   string `json:"name"`
}

func (h *HealthMonitor) Run(ctx context.Context) {
	t := time.NewTicker(h.interval)
	defer t.Stop()
	time.Sleep(20 * time.Second) // dejar arrancar los conectores
	h.CheckAll(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.CheckAll(ctx)
		}
	}
}

func (h *HealthMonitor) CheckAll(ctx context.Context) {
	accts, err := h.store.AllAdAccounts(ctx)
	if err != nil {
		return
	}
	for i := range accts {
		h.Check(ctx, &accts[i])
	}
}

func (h *HealthMonitor) Check(ctx context.Context, a *AdAccount) string {
	url, ok := h.svc.AdsURL(h.store.AdsMode(ctx) == "sandbox", a.Platform)
	if !ok {
		return a.Health
	}
	creds, err := h.sealer.Open(a.CredentialsEnc)
	if err != nil {
		h.store.SetAccountHealth(ctx, a.ID, "error", "no se pudieron descifrar las credenciales")
		return "error"
	}
	var out accountStatusResp
	if err := h.svc.post(ctx, url+"/v1/account-status", 90*time.Second, map[string]any{
		"credentials": json.RawMessage(creds), "account": AccountRef{ExternalID: a.ExternalID, Config: a.Config},
	}, &out); err != nil {
		out = accountStatusResp{Status: "error", Detail: truncate(err.Error(), 300)}
	}
	if _, ok := healthLabel[out.Status]; !ok {
		out.Status = "unknown"
	}
	prev, _ := h.store.SetAccountHealth(ctx, a.ID, out.Status, out.Detail)
	if prev != out.Status && prev != "unknown" {
		slog.Warn("cuenta publicitaria cambió de estado", "tenant", a.TenantID, "platform", a.Platform, "account", a.ExternalID, "from", prev, "to", out.Status, "detail", out.Detail)
	}
	a.Health, a.HealthDetail = out.Status, out.Detail
	return out.Status
}
