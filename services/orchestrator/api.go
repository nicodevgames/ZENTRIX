package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type API struct {
	store    *Store
	svc      *Services
	sealer   *Sealer
	apiKey   string
	mediaDir string
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	mux.HandleFunc("POST /v1/tenants", a.createTenant)
	mux.HandleFunc("GET /v1/tenants/{id}", a.getTenant)
	mux.HandleFunc("POST /v1/tenants/{id}/licenses", a.addLicense)
	mux.HandleFunc("PUT /v1/tenants/{id}/ad-accounts/{platform}", a.putAdAccount)

	mux.HandleFunc("POST /v1/campaigns", a.createCampaign)
	mux.HandleFunc("GET /v1/campaigns", a.listCampaigns)
	mux.HandleFunc("GET /v1/campaigns/{id}", a.getCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/approve", a.approveCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/activate", a.setAdsStatus("ACTIVE"))
	mux.HandleFunc("POST /v1/campaigns/{id}/pause", a.setAdsStatus("PAUSED"))

	// Previsualización de los videos renderizados.
	mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServer(http.Dir(a.mediaDir))))

	return a.auth(mux)
}

func (a *API) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		key := r.Header.Get("X-API-Key")
		if key == "" && strings.HasPrefix(r.URL.Path, "/media/") {
			key = r.URL.Query().Get("key") // para abrir videos en el navegador
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(a.apiKey)) != 1 {
			writeErr(w, http.StatusUnauthorized, errors.New("X-API-Key inválida"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func storeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeErr(w, http.StatusInternalServerError, err)
}

// ---------- tenants ----------

func (a *API) createTenant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string          `json:"name"`
		Brand json.RawMessage `json:"brand"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Name == "" {
		writeErr(w, 400, errors.New("name es obligatorio"))
		return
	}
	t, err := a.store.CreateTenant(r.Context(), in.Name, in.Brand)
	if err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 201, t)
}

func (a *API) getTenant(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := a.store.GetTenant(ctx, r.PathValue("id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	lics, _ := a.store.Licenses(ctx, t.ID)
	accts, _ := a.store.AdAccounts(ctx, t.ID)
	writeJSON(w, 200, map[string]any{"tenant": t, "licenses": lics, "ad_accounts": accts})
}

func (a *API) addLicense(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Jurisdiction  string     `json:"jurisdiction"`
		Regulator     string     `json:"regulator"`
		LicenseNumber string     `json:"license_number"`
		ExpiresAt     *time.Time `json:"expires_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Jurisdiction == "" || in.LicenseNumber == "" {
		writeErr(w, 400, errors.New("jurisdiction y license_number son obligatorios"))
		return
	}
	if _, err := a.store.GetTenant(r.Context(), r.PathValue("id")); err != nil {
		storeErr(w, err)
		return
	}
	l := &License{TenantID: r.PathValue("id"), Jurisdiction: strings.ToUpper(in.Jurisdiction), Regulator: in.Regulator, LicenseNumber: in.LicenseNumber, ExpiresAt: in.ExpiresAt}
	if err := a.store.AddLicense(r.Context(), l); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 201, l)
}

func (a *API) putAdAccount(w http.ResponseWriter, r *http.Request) {
	platform := r.PathValue("platform")
	if platform != "meta" && platform != "google" {
		writeErr(w, 400, errors.New("platform debe ser meta o google"))
		return
	}
	var in struct {
		ExternalID         string          `json:"external_id"`
		Config             json.RawMessage `json:"config"`
		Credentials        json.RawMessage `json:"credentials"`
		CertifiedCountries []string        `json:"certified_countries"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ExternalID == "" || len(in.Credentials) == 0 {
		writeErr(w, 400, errors.New("external_id y credentials son obligatorios"))
		return
	}
	if _, err := a.store.GetTenant(r.Context(), r.PathValue("id")); err != nil {
		storeErr(w, err)
		return
	}
	sealed, err := a.sealer.Seal(in.Credentials)
	if err != nil {
		storeErr(w, err)
		return
	}
	for i := range in.CertifiedCountries {
		in.CertifiedCountries[i] = strings.ToUpper(in.CertifiedCountries[i])
	}
	if in.CertifiedCountries == nil {
		in.CertifiedCountries = []string{}
	}
	acct := &AdAccount{TenantID: r.PathValue("id"), Platform: platform, ExternalID: in.ExternalID, Config: in.Config, CredentialsEnc: sealed, CertifiedCountries: in.CertifiedCountries}
	if err := a.store.UpsertAdAccount(r.Context(), acct); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, acct)
}

// ---------- campañas ----------

func (a *API) createCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TenantID          string          `json:"tenant_id"`
		Name              string          `json:"name"`
		Brief             json.RawMessage `json:"brief"`
		Countries         []string        `json:"countries"`
		Platforms         []string        `json:"platforms"`
		Language          string          `json:"language"`
		LandingURL        string          `json:"landing_url"`
		DailyBudget       float64         `json:"daily_budget"`
		Currency          string          `json:"currency"`
		Variants          int             `json:"variants"`
		AgeMin            int             `json:"age_min"`
		AutoPublish       bool            `json:"auto_publish"`
		ActivateOnPublish bool            `json:"activate_on_publish"`
	}
	if !decode(w, r, &in) {
		return
	}
	var problems []string
	if in.TenantID == "" {
		problems = append(problems, "tenant_id")
	}
	if in.Name == "" {
		problems = append(problems, "name")
	}
	if len(in.Brief) == 0 {
		problems = append(problems, "brief")
	}
	if len(in.Countries) == 0 {
		problems = append(problems, "countries")
	}
	if u, err := url.Parse(in.LandingURL); err != nil || u.Scheme != "https" {
		problems = append(problems, "landing_url (https)")
	}
	if in.DailyBudget <= 0 {
		problems = append(problems, "daily_budget")
	}
	for _, p := range in.Platforms {
		if p != "meta" && p != "google" {
			problems = append(problems, "platforms (meta|google)")
		}
	}
	if len(problems) > 0 {
		writeErr(w, 400, fmt.Errorf("campos inválidos u obligatorios: %s", strings.Join(problems, ", ")))
		return
	}
	if len(in.Platforms) == 0 {
		in.Platforms = []string{"meta", "google"}
	}
	if in.Language == "" {
		in.Language = "es"
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	if in.Variants <= 0 {
		in.Variants = 3
	}
	in.Variants = min(in.Variants, 10)
	if in.AgeMin < 18 {
		in.AgeMin = 18
	}
	for i := range in.Countries {
		in.Countries[i] = strings.ToUpper(in.Countries[i])
	}
	if _, err := a.store.GetTenant(r.Context(), in.TenantID); err != nil {
		storeErr(w, err)
		return
	}
	c := &Campaign{
		TenantID: in.TenantID, Name: in.Name, Brief: in.Brief, Countries: in.Countries, Platforms: in.Platforms,
		Language: in.Language, LandingURL: in.LandingURL, DailyBudgetCents: int64(in.DailyBudget*100 + 0.5), Currency: strings.ToUpper(in.Currency),
		Variants: in.Variants, AgeMin: in.AgeMin, AutoPublish: in.AutoPublish, ActivateOnPublish: in.ActivateOnPublish,
	}
	if err := a.store.CreateCampaign(r.Context(), c); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 202, c)
}

func (a *API) listCampaigns(w http.ResponseWriter, r *http.Request) {
	tid := r.URL.Query().Get("tenant_id")
	if tid == "" {
		writeErr(w, 400, errors.New("tenant_id es obligatorio"))
		return
	}
	cs, err := a.store.ListCampaigns(r.Context(), tid)
	if err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, cs)
}

func (a *API) getCampaign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := a.store.GetCampaign(ctx, r.PathValue("id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	crs, _ := a.store.Creatives(ctx, c.ID)
	pubs, _ := a.store.Publications(ctx, c.ID)
	evs, _ := a.store.Events(ctx, c.ID)
	writeJSON(w, 200, map[string]any{"campaign": c, "creatives": crs, "publications": pubs, "events": evs})
}

// approveCampaign: un humano revisó los videos y autoriza publicar.
func (a *API) approveCampaign(w http.ResponseWriter, r *http.Request) {
	ok, err := a.store.TransitionCampaign(r.Context(), r.PathValue("id"), "review", "approved")
	if err != nil {
		storeErr(w, err)
		return
	}
	if !ok {
		writeErr(w, 409, errors.New("la campaña no está en estado review"))
		return
	}
	a.store.LogEvent(r.Context(), r.PathValue("id"), "approved_by_human", nil)
	writeJSON(w, 200, map[string]string{"status": "approved"})
}

// setAdsStatus activa o pausa todos los anuncios de la campaña en todas las plataformas.
func (a *API) setAdsStatus(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		c, err := a.store.GetCampaign(ctx, r.PathValue("id"))
		if err != nil {
			storeErr(w, err)
			return
		}
		if c.Status != "live" {
			writeErr(w, 409, errors.New("la campaña no está publicada"))
			return
		}
		pubs, _ := a.store.Publications(ctx, c.ID)
		accts, _ := a.store.AdAccounts(ctx, c.TenantID)
		results := map[string]string{}
		for _, acct := range accts {
			url, ok := a.svc.Ads[acct.Platform]
			if !ok {
				continue
			}
			var refs []AdRef
			var ids []string
			for _, p := range pubs {
				if p.Platform == acct.Platform && p.CreativeID != nil {
					var ext map[string]string
					json.Unmarshal(p.ExternalIDs, &ext)
					refs = append(refs, AdRef{CreativeID: *p.CreativeID, ExternalIDs: ext})
					ids = append(ids, p.ID)
				}
			}
			if len(refs) == 0 {
				continue
			}
			creds, err := a.sealer.Open(acct.CredentialsEnc)
			if err != nil {
				results[acct.Platform] = "error: credenciales"
				continue
			}
			err = a.svc.post(ctx, url+"/v1/status", 2*time.Minute, StatusRequest{
				Credentials: creds, Account: AccountRef{ExternalID: acct.ExternalID, Config: acct.Config}, Ads: refs, Status: status,
			}, nil)
			if err != nil {
				results[acct.Platform] = "error: " + err.Error()
				continue
			}
			for _, id := range ids {
				a.store.UpdatePublication(ctx, id, strings.ToLower(status), nil)
			}
			results[acct.Platform] = strings.ToLower(status)
		}
		a.store.LogEvent(ctx, c.ID, "status_"+strings.ToLower(status), results)
		writeJSON(w, 200, results)
	}
}
