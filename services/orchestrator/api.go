package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

type API struct {
	store      *Store
	svc        *Services
	sealer     *Sealer
	ctl        *AdsControl
	strategist *Strategist
	library    *Library
	social     *Social
	health     *HealthMonitor
	apiKey     string
	oauthKey   []byte
	mediaDir   string
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	// Panel web (estático, embebido en el binario).
	web, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(web))
	mux.Handle("GET /{$}", static)
	mux.Handle("GET /app/", http.StripPrefix("/app/", static))

	mux.HandleFunc("GET /v1/overview", a.overview)
	mux.HandleFunc("GET /v1/settings", a.getSettings)
	mux.HandleFunc("PUT /v1/settings", a.putSettings)
	mux.HandleFunc("DELETE /v1/settings/{key}", a.deleteSetting)
	mux.HandleFunc("POST /v1/settings/verify", a.verifySettings)

	mux.HandleFunc("GET /v1/integrations", a.getIntegrations)
	mux.HandleFunc("PUT /v1/integrations", a.putIntegrations)
	mux.HandleFunc("POST /v1/oauth/{platform}/start", a.oauthStart)
	mux.HandleFunc("GET /oauth/{platform}/callback", a.oauthCallback)
	mux.HandleFunc("GET /v1/oauth/pending/{id}", a.getPending)
	mux.HandleFunc("POST /v1/oauth/pending/{id}/select", a.selectPending)

	mux.HandleFunc("GET /v1/tenants", a.listTenants)
	mux.HandleFunc("POST /v1/tenants", a.createTenant)
	mux.HandleFunc("GET /v1/tenants/{id}", a.getTenant)
	mux.HandleFunc("DELETE /v1/tenants/{id}", a.deleteTenant)
	mux.HandleFunc("PATCH /v1/tenants/{id}", a.updateTenant)
	mux.HandleFunc("POST /v1/tenants/{id}/licenses", a.addLicense)
	mux.HandleFunc("DELETE /v1/tenants/{id}/licenses/{lid}", a.deleteLicense)
	mux.HandleFunc("PUT /v1/tenants/{id}/ad-accounts/{platform}", a.putAdAccount)
	mux.HandleFunc("DELETE /v1/tenants/{id}/ad-accounts/{aid}", a.deleteAdAccount)
	mux.HandleFunc("POST /v1/tenants/{id}/ad-accounts/{aid}/default", a.defaultAdAccount)
	mux.HandleFunc("POST /v1/tenants/{id}/ad-accounts/{aid}/check", a.checkAdAccount)
	mux.HandleFunc("PUT /v1/tenants/{id}/autopilot", a.putAutopilot)
	mux.HandleFunc("GET /v1/tenants/{id}/strategy", a.getStrategy)
	mux.HandleFunc("PUT /v1/tenants/{id}/strategy", a.putStrategy)
	mux.HandleFunc("POST /v1/tenants/{id}/strategy/run", a.runStrategy)
	mux.HandleFunc("POST /v1/tenants/{id}/research", a.startResearch)
	mux.HandleFunc("POST /v1/tenants/{id}/assets", a.uploadAsset)
	mux.HandleFunc("GET /v1/tenants/{id}/insights", a.tenantInsights)
	mux.HandleFunc("GET /v1/tenants/{id}/library", a.listLibrary)
	mux.HandleFunc("POST /v1/tenants/{id}/library", a.uploadLibrary)
	mux.HandleFunc("DELETE /v1/tenants/{id}/library/{aid}", a.deleteLibraryAsset)
	mux.HandleFunc("PATCH /v1/tenants/{id}/clips/{cid}", a.patchClip)
	mux.HandleFunc("POST /v1/campaigns/{id}/creatives/{crid}/exclude", a.excludeCreative)
	mux.HandleFunc("GET /v1/tenants/{id}/ad-accounts/{aid}/pixels", a.metaPixels)

	// Redes sociales (publicación orgánica).
	mux.HandleFunc("GET /v1/social", a.socialOverview)
	mux.HandleFunc("GET /v1/tenants/{id}/social", a.getSocial)
	mux.HandleFunc("PUT /v1/tenants/{id}/social", a.putSocial)
	mux.HandleFunc("POST /v1/tenants/{id}/social/publish", a.socialPublishNow)
	mux.HandleFunc("POST /v1/tenants/{id}/social/generate", a.socialGenerate)
	mux.HandleFunc("POST /v1/tenants/{id}/social/skip/{crid}", a.socialSkip)

	mux.HandleFunc("POST /v1/campaigns", a.createCampaign)
	mux.HandleFunc("GET /v1/campaigns", a.listCampaigns)
	mux.HandleFunc("GET /v1/campaigns/{id}", a.getCampaign)
	mux.HandleFunc("DELETE /v1/campaigns/{id}", a.deleteCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/approve", a.approveCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/retry", a.retryCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/activate", a.setAdsStatus("ACTIVE"))
	mux.HandleFunc("POST /v1/campaigns/{id}/pause", a.setAdsStatus("PAUSED"))

	// Videos, miniaturas y assets.
	mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServer(http.Dir(a.mediaDir))))

	return securityHeaders(a.auth(mux))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (a *API) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Públicos: el panel estático y el regreso de Meta/Google (protegido por state firmado).
		if r.URL.Path == "/healthz" || r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/app/") || strings.HasPrefix(r.URL.Path, "/oauth/") {
			next.ServeHTTP(w, r)
			return
		}
		key := r.Header.Get("X-API-Key")
		if key == "" && strings.HasPrefix(r.URL.Path, "/media/") {
			key = r.URL.Query().Get("key") // para <video src> en el panel
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(a.apiKey)) != 1 {
			writeErr(w, http.StatusUnauthorized, errors.New("clave de acceso inválida"))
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

func (a *API) overview(w http.ResponseWriter, r *http.Request) {
	o, err := a.store.Overview(r.Context())
	if err != nil {
		storeErr(w, err)
		return
	}
	_, _, err = a.store.GetSetting(r.Context(), SettingAnthropicKey)
	alerts, _ := a.store.AccountAlerts(r.Context())
	if alerts == nil {
		alerts = []AccountAlert{}
	}
	writeJSON(w, 200, map[string]any{"overview": o, "claude_configured": err == nil, "ads_mode": a.store.AdsMode(r.Context()), "account_alerts": alerts})
}

// ---------- ajustes ----------

func maskKey(k string) string {
	if len(k) <= 20 {
		return "••••"
	}
	return k[:14] + "…" + k[len(k)-4:]
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"anthropic_api_key": map[string]any{"configured": false}}
	if enc, t, err := a.store.GetSetting(r.Context(), SettingAnthropicKey); err == nil {
		if plain, err := a.sealer.Open(enc); err == nil {
			out["anthropic_api_key"] = map[string]any{"configured": true, "hint": maskKey(string(plain)), "updated_at": t}
		}
	}
	out["ads_mode"] = a.store.AdsMode(r.Context())
	writeJSON(w, 200, out)
}

func (a *API) verifyClaudeKey(r *http.Request, key string) (int, error) {
	err := a.svc.post(r.Context(), a.svc.CreativeAI+"/v1/verify-key", 30*time.Second, map[string]string{"anthropic_api_key": key}, nil)
	if err == nil {
		return 200, nil
	}
	msg := err.Error()
	if i := strings.Index(msg, `"detail":"`); i >= 0 {
		msg = strings.TrimSuffix(msg[i+10:], `"}`)
	}
	if strings.Contains(err.Error(), "HTTP 400") {
		return 400, errors.New(msg)
	}
	return 502, errors.New(msg)
}

func (a *API) putSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AnthropicAPIKey *string `json:"anthropic_api_key"`
		AdsMode         *string `json:"ads_mode"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.AdsMode != nil {
		if *in.AdsMode != "live" && *in.AdsMode != "sandbox" {
			writeErr(w, 400, errors.New("ads_mode debe ser live o sandbox"))
			return
		}
		if err := a.store.SetSetting(r.Context(), SettingAdsMode, []byte(*in.AdsMode)); err != nil {
			storeErr(w, err)
			return
		}
	}
	if in.AnthropicAPIKey == nil {
		a.getSettings(w, r)
		return
	}
	k := strings.TrimSpace(*in.AnthropicAPIKey)
	if !strings.HasPrefix(k, "sk-ant-") || len(k) < 40 {
		writeErr(w, 400, errors.New("eso no parece una clave de API de Claude: debe empezar por sk-ant-api03- (créala en platform.claude.com → API Keys)"))
		return
	}
	if code, err := a.verifyClaudeKey(r, k); code == 400 {
		writeErr(w, 400, err)
		return
	}
	enc, err := a.sealer.Seal([]byte(k))
	if err != nil {
		storeErr(w, err)
		return
	}
	if err := a.store.SetSetting(r.Context(), SettingAnthropicKey, enc); err != nil {
		storeErr(w, err)
		return
	}
	a.getSettings(w, r)
}

func (a *API) deleteSetting(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("key") != SettingAnthropicKey {
		writeErr(w, 404, ErrNotFound)
		return
	}
	a.store.DeleteSetting(r.Context(), SettingAnthropicKey)
	a.getSettings(w, r)
}

func (a *API) verifySettings(w http.ResponseWriter, r *http.Request) {
	enc, _, err := a.store.GetSetting(r.Context(), SettingAnthropicKey)
	if err != nil {
		writeErr(w, 400, errors.New("no hay clave de Claude guardada"))
		return
	}
	plain, err := a.sealer.Open(enc)
	if err != nil {
		storeErr(w, err)
		return
	}
	if code, err := a.verifyClaudeKey(r, string(plain)); err != nil {
		writeErr(w, code, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- operadores ----------

func (a *API) listTenants(w http.ResponseWriter, r *http.Request) {
	ts, err := a.store.ListTenants(r.Context())
	if err != nil {
		storeErr(w, err)
		return
	}
	if ts == nil {
		ts = []TenantSummary{}
	}
	writeJSON(w, 200, ts)
}

func (a *API) createTenant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string          `json:"name"`
		Kind  string          `json:"kind"`
		Brand json.RawMessage `json:"brand"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeErr(w, 400, errors.New("el nombre es obligatorio"))
		return
	}
	kind, err := tenantKind(in.Kind)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	t, err := a.store.CreateTenant(r.Context(), strings.TrimSpace(in.Name), kind, in.Brand)
	if err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 201, t)
}

func (a *API) updateTenant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string          `json:"name"`
		Kind  string          `json:"kind"`
		Brand json.RawMessage `json:"brand"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeErr(w, 400, errors.New("el nombre es obligatorio"))
		return
	}
	kind, err := tenantKind(in.Kind)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if len(in.Brand) == 0 {
		in.Brand = json.RawMessage(`{}`)
	}
	if err := a.store.UpdateTenant(r.Context(), r.PathValue("id"), strings.TrimSpace(in.Name), kind, in.Brand); err != nil {
		storeErr(w, err)
		return
	}
	a.getTenant(w, r)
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
	var ap json.RawMessage
	a.store.db.QueryRow(ctx, `SELECT autopilot FROM tenants WHERE id=$1`, t.ID).Scan(&ap)
	if lics == nil {
		lics = []License{}
	}
	if accts == nil {
		accts = []AdAccount{}
	}
	writeJSON(w, 200, map[string]any{"tenant": t, "licenses": lics, "ad_accounts": accts, "autopilot": ap})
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
	if strings.TrimSpace(in.Jurisdiction) == "" || strings.TrimSpace(in.LicenseNumber) == "" {
		writeErr(w, 400, errors.New("jurisdicción y número de licencia son obligatorios"))
		return
	}
	if _, err := a.store.GetTenant(r.Context(), r.PathValue("id")); err != nil {
		storeErr(w, err)
		return
	}
	l := &License{TenantID: r.PathValue("id"), Jurisdiction: strings.ToUpper(strings.TrimSpace(in.Jurisdiction)), Regulator: in.Regulator, LicenseNumber: in.LicenseNumber, ExpiresAt: in.ExpiresAt}
	if err := a.store.AddLicense(r.Context(), l); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 201, l)
}

func (a *API) deleteLicense(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteLicense(r.Context(), r.PathValue("id"), r.PathValue("lid")); err != nil {
		storeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *API) putAdAccount(w http.ResponseWriter, r *http.Request) {
	platform := r.PathValue("platform")
	if platform != "meta" && platform != "google" {
		writeErr(w, 400, errors.New("la plataforma debe ser meta o google"))
		return
	}
	var in struct {
		ID                 string          `json:"id"` // vacío = cuenta nueva
		Label              string          `json:"label"`
		ExternalID         string          `json:"external_id"`
		Config             json.RawMessage `json:"config"`
		Credentials        json.RawMessage `json:"credentials"`
		CertifiedCountries []string        `json:"certified_countries"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	tenantID := r.PathValue("id")
	if _, err := a.store.GetTenant(ctx, tenantID); err != nil {
		storeErr(w, err)
		return
	}
	if strings.TrimSpace(in.ExternalID) == "" {
		writeErr(w, 400, errors.New("el ID de la cuenta publicitaria es obligatorio"))
		return
	}
	var sealed []byte
	hasCreds := len(in.Credentials) > 0 && string(in.Credentials) != "null" && string(in.Credentials) != "{}"
	if hasCreds {
		var err error
		if sealed, err = a.sealer.Seal(in.Credentials); err != nil {
			storeErr(w, err)
			return
		}
	} else if in.ID != "" {
		// Editar sin volver a pegar las credenciales: se conservan las de esa cuenta.
		accts, _ := a.store.AdAccounts(ctx, tenantID)
		for _, ac := range accts {
			if ac.ID == in.ID {
				sealed = ac.CredentialsEnc
			}
		}
	}
	if sealed == nil {
		writeErr(w, 400, errors.New("faltan las credenciales de la cuenta"))
		return
	}
	countries := []string{}
	for _, c := range in.CertifiedCountries {
		if c = strings.ToUpper(strings.TrimSpace(c)); c != "" {
			countries = append(countries, c)
		}
	}
	acct := &AdAccount{ID: in.ID, TenantID: tenantID, Platform: platform, ExternalID: strings.TrimSpace(in.ExternalID), Config: in.Config,
		CredentialsEnc: sealed, CertifiedCountries: countries, Label: strings.TrimSpace(in.Label)}
	if err := a.store.SaveAdAccount(ctx, acct); err != nil {
		storeErr(w, err)
		return
	}
	if hasCreds || in.ID == "" {
		go a.health.Check(context.WithoutCancel(ctx), acct)
	}
	writeJSON(w, 200, acct)
}

func (a *API) deleteAdAccount(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteAdAccount(r.Context(), r.PathValue("id"), r.PathValue("aid")); err != nil {
		storeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *API) defaultAdAccount(w http.ResponseWriter, r *http.Request) {
	if err := a.store.SetDefaultAdAccount(r.Context(), r.PathValue("id"), r.PathValue("aid")); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// checkAdAccount consulta ahora mismo el estado de la cuenta en Meta / Google.
func (a *API) checkAdAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accts, err := a.store.AdAccounts(ctx, r.PathValue("id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	for i := range accts {
		if accts[i].ID == r.PathValue("aid") {
			h := a.health.Check(ctx, &accts[i])
			writeJSON(w, 200, map[string]string{"health": h, "detail": accts[i].HealthDetail})
			return
		}
	}
	storeErr(w, ErrNotFound)
}

func (a *API) putAutopilot(w http.ResponseWriter, r *http.Request) {
	var cfg AutopilotConfig
	if !decode(w, r, &cfg) {
		return
	}
	if cfg.Enabled {
		if err := cfg.Validate(); err != nil {
			writeErr(w, 400, err)
			return
		}
	}
	b, _ := json.Marshal(cfg)
	tag, err := a.store.db.Exec(r.Context(), `UPDATE tenants SET autopilot=$2 WHERE id=$1`, r.PathValue("id"), b)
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

var safeName = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// uploadAsset guarda logos, fondos o música de la marca en MEDIA_DIR/assets/<tenant>/.
func (a *API) uploadAsset(w http.ResponseWriter, r *http.Request) {
	tenantID := r.PathValue("id")
	if _, err := a.store.GetTenant(r.Context(), tenantID); err != nil {
		storeErr(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 100<<20)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, fmt.Errorf("archivo inválido: %w", err))
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	allowed := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".mp4": true, ".mov": true, ".mp3": true, ".wav": true, ".m4a": true}
	if !allowed[ext] {
		writeErr(w, 400, errors.New("formato no permitido (png, jpg, webp, mp4, mov, mp3, wav, m4a)"))
		return
	}
	dir := filepath.Join(a.mediaDir, "assets", tenantID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		storeErr(w, err)
		return
	}
	base := safeName.ReplaceAllString(strings.TrimSuffix(hdr.Filename, filepath.Ext(hdr.Filename)), "-")
	name := fmt.Sprintf("%s-%d%s", strings.Trim(base, "-."), time.Now().UnixNano()%1e6, ext)
	dst, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		storeErr(w, err)
		return
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{
		"path":     filepath.Join(a.mediaDir, "assets", tenantID, name), // ruta absoluta para los conectores
		"relative": filepath.Join(tenantID, name),                       // relativa a assets/ para el renderer
		"url":      "/media/assets/" + tenantID + "/" + name,
	})
}

// ---------- campañas ----------

func (a *API) createCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TenantID          string            `json:"tenant_id"`
		Name              string            `json:"name"`
		Brief             json.RawMessage   `json:"brief"`
		Countries         []string          `json:"countries"`
		Platforms         []string          `json:"platforms"`
		Language          string            `json:"language"`
		LandingURL        string            `json:"landing_url"`
		DailyBudget       float64           `json:"daily_budget"`
		Currency          string            `json:"currency"`
		Variants          int               `json:"variants"`
		AgeMin            int               `json:"age_min"`
		AutoPublish       bool              `json:"auto_publish"`
		ActivateOnPublish bool              `json:"activate_on_publish"`
		Goal              string            `json:"goal"`
		CreativeMode      string            `json:"creative_mode"`
		OwnAssets         []string          `json:"own_assets"`
		AdAccounts        map[string]string `json:"ad_accounts"` // plataforma -> id de cuenta (opcional)
	}
	if !decode(w, r, &in) {
		return
	}
	var problems []string
	if in.CreativeMode != "" && !validModes[in.CreativeMode] {
		problems = append(problems, "modo de video (ai|mix|own)")
	}
	if in.CreativeMode == "own" && len(in.OwnAssets) == 0 {
		problems = append(problems, "elige al menos un video propio")
	}
	if in.Goal != "" && !validGoals[in.Goal] {
		problems = append(problems, "objetivo (clicks|leads|registrations|purchases)")
	}
	if in.TenantID == "" {
		problems = append(problems, "operador")
	}
	if strings.TrimSpace(in.Name) == "" {
		problems = append(problems, "nombre")
	}
	if len(in.Brief) == 0 || string(in.Brief) == `""` {
		problems = append(problems, "brief")
	}
	if len(in.Countries) == 0 {
		problems = append(problems, "países")
	}
	if u, err := url.Parse(in.LandingURL); err != nil || u.Scheme != "https" || u.Host == "" {
		problems = append(problems, "URL de destino (https://…)")
	}
	if in.DailyBudget <= 0 {
		problems = append(problems, "presupuesto diario")
	}
	for _, p := range in.Platforms {
		if p != "meta" && p != "google" {
			problems = append(problems, "plataformas (meta|google)")
		}
	}
	if len(problems) > 0 {
		writeErr(w, 400, fmt.Errorf("revisa: %s", strings.Join(problems, ", ")))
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
		in.Countries[i] = strings.ToUpper(strings.TrimSpace(in.Countries[i]))
	}
	if _, err := a.store.GetTenant(r.Context(), in.TenantID); err != nil {
		storeErr(w, err)
		return
	}
	c := &Campaign{
		TenantID: in.TenantID, Name: strings.TrimSpace(in.Name), Brief: in.Brief, Countries: in.Countries, Platforms: in.Platforms,
		Language: in.Language, LandingURL: in.LandingURL, DailyBudgetCents: int64(in.DailyBudget*100 + 0.5), Currency: strings.ToUpper(in.Currency),
		Variants: in.Variants, AgeMin: in.AgeMin, AutoPublish: in.AutoPublish, ActivateOnPublish: in.ActivateOnPublish, Goal: goalOr(in.Goal),
		CreativeMode: modeOr(in.CreativeMode), OwnAssets: nonNil(in.OwnAssets), AdAccountIDs: map[string]string{},
	}
	if len(in.AdAccounts) > 0 {
		accts, _ := a.store.AdAccounts(r.Context(), in.TenantID)
		for platform, id := range in.AdAccounts {
			if id == "" {
				continue
			}
			ok := false
			for _, ac := range accts {
				if ac.ID == id && ac.Platform == platform {
					ok = true
				}
			}
			if !ok {
				writeErr(w, 400, fmt.Errorf("la cuenta elegida para %s no pertenece a este cliente", platformName(platform)))
				return
			}
			c.AdAccountIDs[platform] = id
		}
	}
	if c.CreativeMode == "own" {
		c.Variants = len(c.OwnAssets)
		for _, id := range c.OwnAssets {
			asset, err := a.store.GetAsset(r.Context(), id)
			if err != nil || asset.TenantID != in.TenantID {
				writeErr(w, 400, errors.New("uno de los videos elegidos no pertenece a este cliente"))
				return
			}
		}
	}
	if err := a.store.CreateCampaign(r.Context(), c); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 202, c)
}

func (a *API) listCampaigns(w http.ResponseWriter, r *http.Request) {
	cs, err := a.store.ListAllCampaigns(r.Context(), r.URL.Query().Get("tenant_id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	if cs == nil {
		cs = []CampaignRow{}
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
	t, _ := a.store.GetTenant(ctx, c.TenantID)
	var source string
	a.store.db.QueryRow(ctx, `SELECT source FROM campaigns WHERE id=$1`, c.ID).Scan(&source)
	if crs == nil {
		crs = []Creative{}
	}
	if pubs == nil {
		pubs = []Publication{}
	}
	if evs == nil {
		evs = []Event{}
	}
	writeJSON(w, 200, map[string]any{"campaign": c, "tenant": t, "source": source, "creatives": crs, "publications": pubs, "events": evs})
}

// approveCampaign: un humano revisó los videos y autoriza publicar.
func (a *API) approveCampaign(w http.ResponseWriter, r *http.Request) {
	if crs, err := a.store.Creatives(r.Context(), r.PathValue("id")); err == nil {
		ok := false
		for _, cr := range crs {
			if cr.Approved && !cr.Excluded {
				ok = true
			}
		}
		if !ok {
			writeErr(w, 409, errors.New("excluiste todas las variantes: deja al menos una para publicar"))
			return
		}
	}
	ok, err := a.store.TransitionCampaign(r.Context(), r.PathValue("id"), "review", "approved")
	if err != nil {
		storeErr(w, err)
		return
	}
	if !ok {
		writeErr(w, 409, errors.New("la campaña no está esperando revisión"))
		return
	}
	a.store.LogEvent(r.Context(), r.PathValue("id"), "approved_by_human", nil)
	writeJSON(w, 200, map[string]string{"status": "approved"})
}

// retryCampaign vuelve a encolar una campaña fallida o rechazada, solo si no publicó nada.
func (a *API) retryCampaign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	pubs, _ := a.store.Publications(ctx, id)
	if len(pubs) > 0 {
		writeErr(w, 409, errors.New("la campaña ya publicó anuncios; crea una nueva para no duplicarlos"))
		return
	}
	tag, err := a.store.db.Exec(ctx, `UPDATE campaigns SET status='queued', error='', updated_at=now() WHERE id=$1 AND status IN ('failed','rejected')`, id)
	if err != nil {
		storeErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, 409, errors.New("solo se pueden reintentar campañas fallidas o rechazadas"))
		return
	}
	a.store.LogEvent(ctx, id, "retried", nil)
	writeJSON(w, 200, map[string]string{"status": "queued"})
}

// setAdsStatus activa o pausa todos los anuncios de la campaña en todas las plataformas.
func (a *API) setAdsStatus(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := a.store.GetCampaign(r.Context(), r.PathValue("id"))
		if err != nil {
			storeErr(w, err)
			return
		}
		if c.Status != "live" {
			writeErr(w, 409, errors.New("la campaña todavía no está publicada"))
			return
		}
		writeJSON(w, 200, a.ctl.SetStatus(r.Context(), c, status))
	}
}

// tenantKind: "operator" = casino que capta jugadores (B2C, exige licencia);
// "b2b" = proveedor de software/servicios para casinos (sin licencia de juego).
func tenantKind(k string) (string, error) {
	switch strings.TrimSpace(k) {
	case "", "operator":
		return "operator", nil
	case "b2b":
		return "b2b", nil
	}
	return "", errors.New("tipo inválido: operator o b2b")
}

// deleteTenant borra el cliente y todo lo suyo en ZENTRIX. Lo ya publicado en
// Meta/Google no se toca: por eso se exige que no haya anuncios activos.
func (a *API) deleteTenant(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var active int
	a.store.db.QueryRow(ctx, `SELECT count(*) FROM publications p JOIN campaigns c ON c.id=p.campaign_id
		WHERE c.tenant_id=$1 AND p.creative_id IS NOT NULL AND p.status='active'`, r.PathValue("id")).Scan(&active)
	if active > 0 {
		writeErr(w, 409, fmt.Errorf("el cliente tiene %d anuncios activos: páusalos antes de eliminarlo", active))
		return
	}
	if err := a.store.DeleteTenant(ctx, r.PathValue("id")); err != nil {
		storeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *API) deleteCampaign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	c, err := a.store.GetCampaign(ctx, id)
	if err != nil {
		storeErr(w, err)
		return
	}
	if IN := map[string]bool{"generating": true, "rendering": true, "publishing": true}; IN[c.Status] {
		writeErr(w, 409, errors.New("la campaña se está procesando; espera a que termine"))
		return
	}
	if n, _ := a.ctl.ActiveAds(ctx, id); n > 0 {
		writeErr(w, 409, fmt.Errorf("la campaña tiene %d anuncios activos: páusalos antes de eliminarla", n))
		return
	}
	if err := a.store.DeleteCampaign(ctx, id); err != nil {
		storeErr(w, err)
		return
	}
	os.RemoveAll(filepath.Join(a.mediaDir, "videos", id))
	w.WriteHeader(204)
}

func (a *API) tenantInsights(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sandbox := a.store.AdsMode(ctx) == "sandbox"
	st, err := a.store.TenantAngleStats(ctx, r.PathValue("id"), sandbox)
	if err != nil {
		storeErr(w, err)
		return
	}
	if st == nil {
		st = []AngleStat{}
	}
	writeJSON(w, 200, map[string]any{"angles": st, "sandbox_data": sandbox})
}

// metaPixels lista los píxeles de la cuenta de Meta conectada (para optimizar por conversiones).
func (a *API) metaPixels(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accts, _ := a.store.AdAccounts(ctx, r.PathValue("id"))
	for _, ac := range accts {
		if ac.Platform != "meta" || ac.ID != r.PathValue("aid") {
			continue
		}
		creds, err := a.sealer.Open(ac.CredentialsEnc)
		if err != nil {
			storeErr(w, err)
			return
		}
		url, _ := a.svc.AdsURL(a.store.AdsMode(ctx) == "sandbox", "meta")
		req := map[string]any{"credentials": json.RawMessage(creds), "account": AccountRef{ExternalID: ac.ExternalID, Config: ac.Config}}
		if r.URL.Query().Get("create") == "1" {
			name := "Web"
			if t, err := a.store.GetTenant(ctx, ac.TenantID); err == nil {
				name = t.Name + " Web"
			}
			req["create_name"] = name
		}
		var out json.RawMessage
		if err := a.svc.post(ctx, url+"/v1/pixels", time.Minute, req, &out); err != nil {
			writeErr(w, 502, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
		return
	}
	writeErr(w, 404, errors.New("primero conecta la cuenta de Meta"))
}
