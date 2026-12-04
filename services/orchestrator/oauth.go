package main

// Conexión de cuentas con un clic: "Conectar con Facebook" / "Conectar con Google".
//
// 1. El panel pide /v1/oauth/{platform}/start → URL de login de Meta o Google.
// 2. El proveedor redirige a /oauth/{platform}/callback con un código.
// 3. Se cambia el código por un token, se listan las cuentas publicitarias (y páginas en Meta)
//    y se guarda todo cifrado como "pendiente".
// 4. El panel muestra las cuentas; el usuario elige y queda conectada.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const SettingIntegrations = "integrations"

// Integrations: credenciales de la app de la plataforma (las crea una sola vez el dueño de ZENTRIX).
type Integrations struct {
	MetaAppID            string `json:"meta_app_id"`
	MetaAppSecret        string `json:"meta_app_secret"`
	GoogleClientID       string `json:"google_client_id"`
	GoogleClientSecret   string `json:"google_client_secret"`
	GoogleDeveloperToken string `json:"google_developer_token"`
	// Calidad de video
	ElevenLabsKey   string `json:"elevenlabs_api_key"`
	ElevenLabsVoice string `json:"elevenlabs_voice_id"`
	PexelsKey       string `json:"pexels_api_key"`
	PixabayKey      string `json:"pixabay_api_key"`
}

func (i Integrations) MetaReady() bool { return i.MetaAppID != "" && i.MetaAppSecret != "" }
func (i Integrations) GoogleReady() bool {
	// El developer token ya no es obligatorio (Google lo retiró en 2026; el acceso va por el proyecto de Cloud).
	return i.GoogleClientID != "" && i.GoogleClientSecret != ""
}

var (
	metaGraph    = envDefault("META_GRAPH_URL", "https://graph.facebook.com/v23.0")
	metaDialog   = envDefault("META_DIALOG_URL", "https://www.facebook.com/v23.0/dialog/oauth")
	googleAuth   = envDefault("GOOGLE_AUTH_URL", "https://accounts.google.com/o/oauth2/v2/auth")
	googleToken  = envDefault("GOOGLE_TOKEN_URL", "https://oauth2.googleapis.com/token")
	metaScopes   = "ads_management,ads_read,business_management,pages_show_list,pages_read_engagement,pages_manage_posts,instagram_basic,instagram_content_publish"
	googleScopes = "https://www.googleapis.com/auth/adwords https://www.googleapis.com/auth/youtube.upload"
	oauthHTTP    = &http.Client{Timeout: 30 * time.Second}
)

func envDefault(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func (a *API) integrations(ctx context.Context) Integrations {
	return loadIntegrations(ctx, a.store, a.sealer)
}

func loadIntegrations(ctx context.Context, st *Store, sealer *Sealer) Integrations {
	var in Integrations
	if enc, _, err := st.GetSetting(ctx, SettingIntegrations); err == nil {
		if plain, err := sealer.Open(enc); err == nil {
			json.Unmarshal(plain, &in)
		}
	}
	return in
}

// publicBase: URL pública con la que el navegador ve el panel (respeta el proxy HTTPS).
func publicBase(r *http.Request) string {
	if u := os.Getenv("PUBLIC_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return scheme + "://" + host
}

func redirectURI(r *http.Request, platform string) string {
	return publicBase(r) + "/oauth/" + platform + "/callback"
}

// ---------- state firmado ----------

type oauthState struct {
	Tenant   string `json:"t"`
	Platform string `json:"p"`
	Nonce    string `json:"n"`
	Exp      int64  `json:"e"`
}

func (a *API) signState(s oauthState) string {
	b, _ := json.Marshal(s)
	payload := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, a.oauthKey)
	m.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *API) verifyState(raw string) (oauthState, error) {
	var s oauthState
	payload, sig, ok := strings.Cut(raw, ".")
	if !ok {
		return s, errors.New("state inválido")
	}
	m := hmac.New(sha256.New, a.oauthKey)
	m.Write([]byte(payload))
	want := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return s, errors.New("state inválido")
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return s, errors.New("state inválido")
	}
	if time.Now().Unix() > s.Exp {
		return s, errors.New("el enlace de conexión expiró; vuelve a intentarlo")
	}
	return s, nil
}

func nonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------- pendientes (tokens a la espera de elegir cuenta) ----------

type pendingOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency,omitempty"`
	Extra    string `json:"extra,omitempty"` // instagram id (páginas) / "manager" (Google)
}

type pendingConn struct {
	Tenant   string          `json:"tenant"`
	Platform string          `json:"platform"`
	Creds    json.RawMessage `json:"creds"`
	Accounts []pendingOption `json:"accounts"`
	Pages    []pendingOption `json:"pages,omitempty"`
	Created  time.Time       `json:"created"`
}

func (a *API) savePending(ctx context.Context, id string, p pendingConn) error {
	b, _ := json.Marshal(p)
	enc, err := a.sealer.Seal(b)
	if err != nil {
		return err
	}
	a.store.db.Exec(ctx, `DELETE FROM settings WHERE key LIKE 'oauth:%' AND updated_at < now() - interval '1 hour'`)
	return a.store.SetSetting(ctx, "oauth:"+id, enc)
}

func (a *API) loadPending(ctx context.Context, id string) (*pendingConn, error) {
	if len(id) != 32 {
		return nil, ErrNotFound
	}
	enc, t, err := a.store.GetSetting(ctx, "oauth:"+id)
	if err != nil {
		return nil, err
	}
	if time.Since(t) > time.Hour {
		a.store.DeleteSetting(ctx, "oauth:"+id)
		return nil, errors.New("la conexión expiró; vuelve a conectar")
	}
	plain, err := a.sealer.Open(enc)
	if err != nil {
		return nil, err
	}
	var p pendingConn
	return &p, json.Unmarshal(plain, &p)
}

// ---------- handlers ----------

func (a *API) getIntegrations(w http.ResponseWriter, r *http.Request) {
	in := a.integrations(r.Context())
	mask := func(s string) string {
		if s == "" {
			return ""
		}
		if len(s) <= 8 {
			return "••••"
		}
		return s[:4] + "…" + s[len(s)-4:]
	}
	writeJSON(w, 200, map[string]any{
		"meta":   map[string]any{"ready": in.MetaReady(), "app_id": in.MetaAppID, "app_secret": mask(in.MetaAppSecret), "redirect_uri": redirectURI(r, "meta")},
		"google": map[string]any{"ready": in.GoogleReady(), "client_id": in.GoogleClientID, "client_secret": mask(in.GoogleClientSecret), "developer_token": mask(in.GoogleDeveloperToken), "redirect_uri": redirectURI(r, "google")},
		"video": map[string]any{"elevenlabs_api_key": mask(in.ElevenLabsKey), "elevenlabs_voice_id": in.ElevenLabsVoice, "pexels_api_key": mask(in.PexelsKey), "pixabay_api_key": mask(in.PixabayKey),
			"tts_ready": in.ElevenLabsKey != "", "stock_ready": in.PexelsKey != "" || in.PixabayKey != ""},
		"public_url": publicBase(r),
		"https":      strings.HasPrefix(publicBase(r), "https://"),
		"ip_host":    isIPHost(publicBase(r)),
	})
}

func isIPHost(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || strings.Count(h, ".") == 3 && strings.Trim(h, "0123456789.") == ""
}

func (a *API) putIntegrations(w http.ResponseWriter, r *http.Request) {
	var in Integrations
	if !decode(w, r, &in) {
		return
	}
	cur := a.integrations(r.Context())
	set := func(dst *string, v string) {
		if v = strings.TrimSpace(v); v != "" {
			*dst = v
		}
	}
	set(&cur.MetaAppID, in.MetaAppID)
	set(&cur.MetaAppSecret, in.MetaAppSecret)
	set(&cur.GoogleClientID, in.GoogleClientID)
	set(&cur.GoogleClientSecret, in.GoogleClientSecret)
	set(&cur.GoogleDeveloperToken, in.GoogleDeveloperToken)
	set(&cur.ElevenLabsKey, in.ElevenLabsKey)
	set(&cur.ElevenLabsVoice, in.ElevenLabsVoice)
	set(&cur.PexelsKey, in.PexelsKey)
	set(&cur.PixabayKey, in.PixabayKey)
	b, _ := json.Marshal(cur)
	enc, err := a.sealer.Seal(b)
	if err != nil {
		storeErr(w, err)
		return
	}
	if err := a.store.SetSetting(r.Context(), SettingIntegrations, enc); err != nil {
		storeErr(w, err)
		return
	}
	a.getIntegrations(w, r)
}

func (a *API) oauthStart(w http.ResponseWriter, r *http.Request) {
	platform := r.PathValue("platform")
	var in struct {
		TenantID string `json:"tenant_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if _, err := a.store.GetTenant(r.Context(), in.TenantID); err != nil {
		storeErr(w, err)
		return
	}
	integ := a.integrations(r.Context())
	st := a.signState(oauthState{Tenant: in.TenantID, Platform: platform, Nonce: nonce(), Exp: time.Now().Add(15 * time.Minute).Unix()})
	var u string
	switch platform {
	case "meta":
		if !integ.MetaReady() {
			writeErr(w, 400, errors.New("falta configurar la app de Meta en Ajustes → Integraciones"))
			return
		}
		u = metaDialog + "?" + url.Values{"client_id": {integ.MetaAppID}, "redirect_uri": {redirectURI(r, "meta")}, "state": {st}, "scope": {metaScopes}, "response_type": {"code"}}.Encode()
	case "google":
		if !integ.GoogleReady() {
			writeErr(w, 400, errors.New("falta configurar Google en Ajustes → Integraciones"))
			return
		}
		u = googleAuth + "?" + url.Values{"client_id": {integ.GoogleClientID}, "redirect_uri": {redirectURI(r, "google")}, "state": {st}, "scope": {googleScopes},
			"response_type": {"code"}, "access_type": {"offline"}, "prompt": {"consent"}, "include_granted_scopes": {"true"}}.Encode()
	default:
		writeErr(w, 404, ErrNotFound)
		return
	}
	writeJSON(w, 200, map[string]string{"url": u})
}

// oauthCallback es público: llega desde el navegador tras el login en Meta/Google.
func (a *API) oauthCallback(w http.ResponseWriter, r *http.Request) {
	platform := r.PathValue("platform")
	q := r.URL.Query()
	back := func(tenant, params string) {
		dest := "/#/clientes"
		if tenant != "" {
			dest = "/#/clientes/" + tenant + "/cuentas"
		}
		http.Redirect(w, r, dest+"?"+params, http.StatusFound)
	}
	st, err := a.verifyState(q.Get("state"))
	if err != nil || st.Platform != platform {
		back("", "oauth_error="+url.QueryEscape("enlace de conexión inválido o expirado"))
		return
	}
	if e := q.Get("error"); e != "" {
		msg := q.Get("error_description")
		if msg == "" {
			msg = q.Get("error_reason")
		}
		if msg == "" {
			msg = e
		}
		back(st.Tenant, "oauth_error="+url.QueryEscape("se canceló la conexión: "+msg))
		return
	}
	code := q.Get("code")
	if code == "" {
		back(st.Tenant, "oauth_error="+url.QueryEscape("no llegó el código de autorización"))
		return
	}
	ctx := r.Context()
	integ := a.integrations(ctx)
	var p *pendingConn
	if platform == "meta" {
		p, err = a.metaExchange(ctx, integ, redirectURI(r, "meta"), code)
	} else {
		p, err = a.googleExchange(ctx, integ, redirectURI(r, "google"), code)
	}
	if err != nil {
		back(st.Tenant, "oauth_error="+url.QueryEscape(err.Error()))
		return
	}
	p.Tenant, p.Platform, p.Created = st.Tenant, platform, time.Now()
	id := nonce()
	if err := a.savePending(ctx, id, *p); err != nil {
		back(st.Tenant, "oauth_error="+url.QueryEscape(err.Error()))
		return
	}
	back(st.Tenant, "oauth="+id)
}

func getJSON(ctx context.Context, u string, out any) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := oauthHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		json.Unmarshal(b, &e)
		if e.Error.Message != "" {
			return errors.New(e.Error.Message)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(b, out)
}

func (a *API) metaExchange(ctx context.Context, in Integrations, redirect, code string) (*pendingConn, error) {
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := getJSON(ctx, metaGraph+"/oauth/access_token?"+url.Values{"client_id": {in.MetaAppID}, "client_secret": {in.MetaAppSecret}, "redirect_uri": {redirect}, "code": {code}}.Encode(), &tok); err != nil {
		return nil, fmt.Errorf("Meta rechazó el código: %w", err)
	}
	// Token de larga duración (~60 días).
	var long struct {
		AccessToken string `json:"access_token"`
	}
	if err := getJSON(ctx, metaGraph+"/oauth/access_token?"+url.Values{"grant_type": {"fb_exchange_token"}, "client_id": {in.MetaAppID}, "client_secret": {in.MetaAppSecret}, "fb_exchange_token": {tok.AccessToken}}.Encode(), &long); err == nil && long.AccessToken != "" {
		tok.AccessToken = long.AccessToken
	}
	var accts struct {
		Data []struct {
			AccountID string `json:"account_id"`
			Name      string `json:"name"`
			Currency  string `json:"currency"`
		} `json:"data"`
	}
	if err := getJSON(ctx, metaGraph+"/me/adaccounts?"+url.Values{"fields": {"account_id,name,currency"}, "limit": {"200"}, "access_token": {tok.AccessToken}}.Encode(), &accts); err != nil {
		return nil, fmt.Errorf("no se pudieron leer las cuentas publicitarias: %w", err)
	}
	var pages struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			IG   *struct {
				ID string `json:"id"`
			} `json:"instagram_business_account"`
		} `json:"data"`
	}
	getJSON(ctx, metaGraph+"/me/accounts?"+url.Values{"fields": {"id,name,instagram_business_account"}, "limit": {"200"}, "access_token": {tok.AccessToken}}.Encode(), &pages)
	p := &pendingConn{}
	p.Creds, _ = json.Marshal(map[string]string{"access_token": tok.AccessToken, "app_id": in.MetaAppID, "app_secret": in.MetaAppSecret})
	for _, ac := range accts.Data {
		p.Accounts = append(p.Accounts, pendingOption{ID: "act_" + ac.AccountID, Name: ac.Name, Currency: ac.Currency})
	}
	for _, pg := range pages.Data {
		o := pendingOption{ID: pg.ID, Name: pg.Name}
		if pg.IG != nil {
			o.Extra = pg.IG.ID
		}
		p.Pages = append(p.Pages, o)
	}
	if len(p.Accounts) == 0 {
		return nil, errors.New("tu usuario de Facebook no tiene cuentas publicitarias; créala en Business Manager y vuelve a conectar")
	}
	return p, nil
}

func (a *API) googleExchange(ctx context.Context, in Integrations, redirect, code string) (*pendingConn, error) {
	form := url.Values{"code": {code}, "client_id": {in.GoogleClientID}, "client_secret": {in.GoogleClientSecret}, "redirect_uri": {redirect}, "grant_type": {"authorization_code"}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, googleToken, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := oauthHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo contactar a Google: %w", err)
	}
	defer resp.Body.Close()
	var tok struct {
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
		Desc         string `json:"error_description"`
	}
	json.NewDecoder(resp.Body).Decode(&tok)
	if tok.RefreshToken == "" {
		msg := tok.Desc
		if msg == "" {
			msg = tok.Error
		}
		if msg == "" {
			msg = "Google no devolvió un refresh token"
		}
		return nil, fmt.Errorf("Google rechazó el código: %s", msg)
	}
	creds := map[string]string{"developer_token": in.GoogleDeveloperToken, "client_id": in.GoogleClientID, "client_secret": in.GoogleClientSecret, "refresh_token": tok.RefreshToken}
	var out struct {
		Accounts []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Currency string `json:"currency"`
			Manager  bool   `json:"manager"`
		} `json:"accounts"`
	}
	if err := a.svc.post(ctx, a.svc.Ads["google"]+"/v1/accounts", 90*time.Second, map[string]any{"credentials": creds}, &out); err != nil {
		return nil, fmt.Errorf("no se pudieron leer tus cuentas de Google Ads: %w", err)
	}
	p := &pendingConn{}
	p.Creds, _ = json.Marshal(creds)
	for _, ac := range out.Accounts {
		o := pendingOption{ID: ac.ID, Name: ac.Name, Currency: ac.Currency}
		if ac.Manager {
			o.Extra = "manager"
		}
		p.Accounts = append(p.Accounts, o)
	}
	if len(p.Accounts) == 0 {
		return nil, errors.New("tu usuario de Google no tiene cuentas de Google Ads")
	}
	return p, nil
}

func (a *API) getPending(w http.ResponseWriter, r *http.Request) {
	p, err := a.loadPending(r.Context(), r.PathValue("id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"tenant_id": p.Tenant, "platform": p.Platform, "accounts": p.Accounts, "pages": p.Pages})
}

func (a *API) selectPending(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AccountID          string   `json:"account_id"`
		PageID             string   `json:"page_id"`
		BusinessName       string   `json:"business_name"`
		CertifiedCountries []string `json:"certified_countries"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	p, err := a.loadPending(ctx, id)
	if err != nil {
		storeErr(w, err)
		return
	}
	valid := func(list []pendingOption, v string) *pendingOption {
		for i := range list {
			if list[i].ID == v {
				return &list[i]
			}
		}
		return nil
	}
	acct := valid(p.Accounts, in.AccountID)
	if acct == nil {
		writeErr(w, 400, errors.New("elige una cuenta publicitaria de la lista"))
		return
	}
	t, err := a.store.GetTenant(ctx, p.Tenant)
	if err != nil {
		storeErr(w, err)
		return
	}
	var brand map[string]any
	json.Unmarshal(t.Brand, &brand)
	cfg := map[string]any{}
	if p.Platform == "meta" {
		page := valid(p.Pages, in.PageID)
		if page == nil {
			writeErr(w, 400, errors.New("elige la página de Facebook que firmará los anuncios"))
			return
		}
		cfg["page_id"] = page.ID
		cfg["page_name"] = page.Name
		if page.Extra != "" {
			cfg["instagram_user_id"] = page.Extra
		}
	} else {
		name := strings.TrimSpace(in.BusinessName)
		if name == "" {
			name = t.Name
		}
		if len([]rune(name)) > 25 {
			name = string([]rune(name)[:25])
		}
		cfg["business_name"] = name
		if lp, _ := brand["logo_path"].(string); lp != "" {
			cfg["logo_path"] = a.mediaDir + "/assets/" + lp
		}
	}
	cfg["account_name"] = acct.Name
	cfgJSON, _ := json.Marshal(cfg)
	sealed, err := a.sealer.Seal(p.Creds)
	if err != nil {
		storeErr(w, err)
		return
	}
	countries := []string{}
	for _, c := range in.CertifiedCountries {
		if c = strings.ToUpper(strings.TrimSpace(c)); c != "" {
			countries = append(countries, c)
		}
	}
	ac := &AdAccount{TenantID: p.Tenant, Platform: p.Platform, ExternalID: acct.ID, Config: cfgJSON, CredentialsEnc: sealed, CertifiedCountries: countries, Label: acct.Name}
	if err := a.store.SaveAdAccount(ctx, ac); err != nil {
		storeErr(w, err)
		return
	}
	a.store.DeleteSetting(ctx, "oauth:"+id)
	go a.health.Check(context.WithoutCancel(ctx), ac)
	writeJSON(w, 200, ac)
}
