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
	results := map[string]string{}
	for _, acct := range accts {
		var refs []AdRef
		var ids []string
		sandbox := false
		for _, p := range pubs {
			if p.Platform == acct.Platform && p.CreativeID != nil {
				sandbox = sandbox || isSandboxPub(p.ExternalIDs)
				var ext map[string]string
				json.Unmarshal(p.ExternalIDs, &ext)
				refs = append(refs, AdRef{CreativeID: *p.CreativeID, ExternalIDs: ext})
				ids = append(ids, p.ID)
			}
		}
		if len(refs) == 0 {
			continue
		}
		url, ok := c.svc.AdsURL(sandbox, acct.Platform)
		if !ok {
			results[acct.Platform] = "error: conector no configurado"
			continue
		}
		creds, err := c.sealer.Open(acct.CredentialsEnc)
		if err != nil {
			results[acct.Platform] = "error: credenciales"
			continue
		}
		err = c.svc.post(ctx, url+"/v1/status", 2*time.Minute, StatusRequest{
			Credentials: creds, Account: AccountRef{ExternalID: acct.ExternalID, Config: acct.Config}, Ads: refs, Status: status,
		}, nil)
		if err != nil {
			results[acct.Platform] = "error: " + err.Error()
			continue
		}
		for _, id := range ids {
			c.store.UpdatePublication(ctx, id, strings.ToLower(status), nil)
		}
		results[acct.Platform] = strings.ToLower(status)
	}
	c.store.LogEvent(ctx, camp.ID, "status_"+strings.ToLower(status), results)
	return results
}
