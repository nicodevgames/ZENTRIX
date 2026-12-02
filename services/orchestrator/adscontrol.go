package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// AdsControl activa o pausa los anuncios de una campaña en todas sus plataformas.
type AdsControl struct {
	store  *Store
	svc    *Services
	sealer *Sealer
}

func (c *AdsControl) ActiveAds(ctx context.Context, campaignID string) (int, error) {
	var n int
	err := c.store.db.QueryRow(ctx, `SELECT count(*) FROM publications WHERE campaign_id=$1 AND creative_id IS NOT NULL AND status='active'`, campaignID).Scan(&n)
	return n, err
}

func (c *AdsControl) SetStatus(ctx context.Context, camp *Campaign, status string) map[string]string {
	pubs, _ := c.store.Publications(ctx, camp.ID)
	accts, _ := c.store.AdAccounts(ctx, camp.TenantID)
	type group struct {
		acct    *AdAccount
		refs    []AdRef
		ids     []string
		sandbox bool
	}
	groups := map[string]*group{}
	var order []string
	results := map[string]string{}
	for _, p := range pubs {
		if p.CreativeID == nil {
			continue
		}
		acct := accountForPub(accts, p)
		if acct == nil {
			results[p.Platform] = "error: la cuenta con la que se publicó ya no está conectada"
			continue
		}
		g := groups[acct.ID]
		if g == nil {
			g = &group{acct: acct}
			groups[acct.ID] = g
			order = append(order, acct.ID)
		}
		var ext map[string]string
		json.Unmarshal(p.ExternalIDs, &ext)
		g.refs = append(g.refs, AdRef{CreativeID: *p.CreativeID, ExternalIDs: ext})
		g.ids = append(g.ids, p.ID)
		g.sandbox = g.sandbox || isSandboxPub(p.ExternalIDs)
	}
	for _, id := range order {
		g := groups[id]
		key := g.acct.Platform
		url, ok := c.svc.AdsURL(g.sandbox, g.acct.Platform)
		if !ok {
			results[key] = "error: conector no configurado"
			continue
		}
		creds, err := c.sealer.Open(g.acct.CredentialsEnc)
		if err != nil {
			results[key] = "error: credenciales"
			continue
		}
		err = c.svc.post(ctx, url+"/v1/status", 2*time.Minute, StatusRequest{
			Credentials: creds, Account: AccountRef{ExternalID: g.acct.ExternalID, Config: g.acct.Config}, Ads: g.refs, Status: status,
		}, nil)
		if err != nil {
			results[key] = "error: " + err.Error()
			continue
		}
		for _, id := range g.ids {
			c.store.UpdatePublication(ctx, id, strings.ToLower(status), nil)
		}
		results[key] = strings.ToLower(status)
	}
	c.store.LogEvent(ctx, camp.ID, "status_"+strings.ToLower(status), results)
	return results
}
