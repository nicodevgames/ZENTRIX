package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // la imagen distroless no trae zonas horarias
)

// ───────────────────────── redes sociales (publicación orgánica) ─────────────────────────
//
// ZENTRIX publica solo los videos verticales (9:16) de las campañas del cliente en sus redes,
// como máximo SocialMaxPerDay veces al día, en los horarios elegidos. Cada video se publica
// una sola vez por red. Cuando se acaban, crea una tanda nueva de videos pensada para redes.

const SocialMaxPerDay = 2

// Redes conocidas, en el orden en que se muestran. socialReady marca las que ya publican.
var SocialNetworks = []string{"youtube", "instagram", "facebook", "tiktok", "linkedin"}
var socialReady = map[string]bool{"youtube": true, "instagram": true, "facebook": true}

type SocialConfig struct {
	Enabled      bool     `json:"enabled"`
	Networks     []string `json:"networks"`
	Slots        []string `json:"slots"`    // "HH:MM" en hora local
	Timezone     string   `json:"timezone"` // IANA, p. ej. America/Bogota
	Hashtags     string   `json:"hashtags"`
	AutoGenerate bool     `json:"auto_generate"` // crear videos nuevos cuando se acaben
}

func (c *SocialConfig) Normalize() error {
	if c.Timezone == "" {
		c.Timezone = "America/Bogota"
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("zona horaria inválida: %s", c.Timezone)
	}
	var slots []string
	for _, s := range c.Slots {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		t, err := time.Parse("15:04", s)
		if err != nil {
			return fmt.Errorf("hora inválida: %s (usa HH:MM)", s)
		}
		s = t.Format("15:04")
		if !slices.Contains(slots, s) {
			slots = append(slots, s)
		}
	}
	sort.Strings(slots)
	if len(slots) > SocialMaxPerDay {
		return fmt.Errorf("máximo %d publicaciones al día", SocialMaxPerDay)
	}
	if len(slots) == 0 {
		slots = []string{"09:00", "18:00"}
	}
	c.Slots = slots
	var nets []string
	for _, n := range c.Networks {
		n = strings.ToLower(strings.TrimSpace(n))
		if slices.Contains(SocialNetworks, n) && !slices.Contains(nets, n) {
			nets = append(nets, n)
		}
	}
	if len(nets) == 0 {
		nets = []string{"youtube"}
	}
	c.Networks = nets
	c.Hashtags = strings.TrimSpace(c.Hashtags)
	return nil
}

type SocialPost struct {
	ID          string     `json:"id"`
	Network     string     `json:"network"`
	CreativeID  *string    `json:"creative_id"`
	CampaignID  *string    `json:"campaign_id"`
	Slot        string     `json:"slot"`
	Title       string     `json:"title"`
	Caption     string     `json:"caption"`
	Status      string     `json:"status"`
	ExternalID  string     `json:"external_id"`
	URL         string     `json:"url"`
	Error       string     `json:"error"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at"`
	Thumbnail   string     `json:"thumbnail"`
}

// socialItem es un video listo para publicar.
type socialItem struct {
	CreativeID   string  `json:"creative_id"`
	CampaignID   string  `json:"campaign_id"`
	CampaignName string  `json:"campaign_name"`
	Headline     string  `json:"headline"`
	Video        string  `json:"video"`
	Thumbnail    string  `json:"thumbnail"`
	DurationS    float64 `json:"duration_s"`
	script       Script
	landing      string
}

type Social struct {
	store    *Store
	svc      *Services
	sealer   *Sealer
	interval time.Duration
	mu       sync.Mutex
	busy     map[string]bool // tenant:network con una subida en curso
}

func NewSocial(store *Store, svc *Services, sealer *Sealer) *Social {
	return &Social{store: store, svc: svc, sealer: sealer, interval: time.Minute, busy: map[string]bool{}}
}

func (s *Social) Run(ctx context.Context) {
	// Lo que quedó subiéndose al reiniciar se marca como fallido (la caché de ads-google evita duplicar el video).
	s.store.db.Exec(ctx, `UPDATE social_posts SET status='failed', error='interrumpida por un reinicio del servidor' WHERE status='publishing'`)
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx)
		}
	}
}

func (s *Social) tick(ctx context.Context) {
	s.store.db.Exec(ctx, `UPDATE social_posts SET status='failed', error='la subida tardó demasiado' WHERE status='publishing' AND created_at < now() - interval '45 minutes'`)
	rows, err := s.store.db.Query(ctx, `SELECT id, social FROM tenants WHERE social->>'enabled' = 'true'`)
	if err != nil {
		slog.Error("social", "err", err)
		return
	}
	type t struct {
		id  string
		cfg SocialConfig
	}
	var list []t
	for rows.Next() {
		var x t
		var raw []byte
		if rows.Scan(&x.id, &raw) == nil && json.Unmarshal(raw, &x.cfg) == nil && x.cfg.Normalize() == nil {
			list = append(list, x)
		}
	}
	rows.Close()
	for _, x := range list {
		s.handle(ctx, x.id, x.cfg)
	}
}

func (s *Social) handle(ctx context.Context, tenantID string, cfg SocialConfig) {
	loc, _ := time.LoadLocation(cfg.Timezone)
	now := time.Now().In(loc)
	today := now.Format("2006-01-02")
	for _, network := range cfg.Networks {
		if !socialReady[network] {
			continue
		}
		for _, slot := range cfg.Slots {
			at, err := time.ParseInLocation("2006-01-02 15:04", today+" "+slot, loc)
			// Si el servidor estuvo apagado más de 3 h después del horario, ese turno se salta.
			if err != nil || now.Before(at) || now.Sub(at) > 3*time.Hour {
				continue
			}
			key := today + " " + slot
			var exists bool
			s.store.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social_posts WHERE tenant_id=$1 AND network=$2 AND slot=$3)`, tenantID, network, key).Scan(&exists)
			if exists || s.countToday(ctx, tenantID, network, loc) >= SocialMaxPerDay {
				continue
			}
			if _, err := s.Publish(ctx, tenantID, network, key, cfg); err != nil && !errors.Is(err, errNoContent) && !errors.Is(err, errBusy) {
				slog.Warn("social: publicación", "tenant", tenantID, "network", network, "err", err)
			}
		}
	}
	if cfg.AutoGenerate {
		if err := s.ensureContent(ctx, tenantID, cfg); err != nil {
			slog.Debug("social: generar contenido", "tenant", tenantID, "err", err)
		}
	}
}

func (s *Social) countToday(ctx context.Context, tenantID, network string, loc *time.Location) int {
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var n int
	s.store.db.QueryRow(ctx, `SELECT count(*) FROM social_posts WHERE tenant_id=$1 AND network=$2 AND status IN ('published','publishing') AND created_at >= $3`,
		tenantID, network, start).Scan(&n)
	return n
}

var (
	errNoContent = errors.New("no hay videos nuevos para publicar")
	errBusy      = errors.New("ya hay una publicación en curso para esta red")
)

// Publish reserva el turno, elige el siguiente video y lo sube en segundo plano.
func (s *Social) Publish(ctx context.Context, tenantID, network, slot string, cfg SocialConfig) (*SocialPost, error) {
	if !socialReady[network] {
		return nil, fmt.Errorf("%s todavía no está disponible", networkName(network))
	}
	lock := tenantID + ":" + network
	s.mu.Lock()
	if s.busy[lock] {
		s.mu.Unlock()
		return nil, errBusy
	}
	s.busy[lock] = true
	s.mu.Unlock()
	release := func() { s.mu.Lock(); delete(s.busy, lock); s.mu.Unlock() }

	items, err := s.queue(ctx, tenantID, network, 1)
	if err != nil {
		release()
		return nil, err
	}
	if len(items) == 0 {
		release()
		return nil, errNoContent
	}
	it := items[0]
	title, caption, tags := socialText(it.script, it.landing, cfg.Hashtags, network)
	p := &SocialPost{Network: network, CreativeID: &it.CreativeID, CampaignID: &it.CampaignID, Slot: slot, Title: title, Caption: caption, Status: "publishing", Thumbnail: it.Thumbnail}
	err = s.store.db.QueryRow(ctx, `INSERT INTO social_posts(tenant_id, network, creative_id, campaign_id, slot, title, caption)
		VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (tenant_id, network, slot) DO NOTHING RETURNING id, created_at`,
		tenantID, network, it.CreativeID, it.CampaignID, slot, title, caption).Scan(&p.ID, &p.CreatedAt)
	if err != nil {
		release()
		return nil, errBusy // otro proceso tomó este turno
	}
	go func() {
		defer release()
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 40*time.Minute)
		defer cancel()
		id, link, err := s.upload(bg, tenantID, network, it, title, caption, tags)
		if err != nil {
			slog.Warn("social: subida falló", "tenant", tenantID, "network", network, "err", err)
			s.store.db.Exec(bg, `UPDATE social_posts SET status='failed', error=$2 WHERE id=$1`, p.ID, err.Error())
			return
		}
		s.store.db.Exec(bg, `UPDATE social_posts SET status='published', external_id=$2, url=$3, error='', published_at=now() WHERE id=$1`, p.ID, id, link)
		slog.Info("social: publicado", "tenant", tenantID, "network", network, "url", link)
	}()
	return p, nil
}

func (s *Social) upload(ctx context.Context, tenantID, network string, it socialItem, title, caption string, tags []string) (string, string, error) {
	switch network {
	case "youtube":
		accts, err := s.store.AdAccounts(ctx, tenantID)
		if err != nil {
			return "", "", err
		}
		acct, err := pickAccount(accts, "google", nil)
		if err != nil {
			return "", "", errors.New("conecta la cuenta de Google (la misma del canal de YouTube) en Clientes → Cuentas")
		}
		creds, err := s.sealer.Open(acct.CredentialsEnc)
		if err != nil {
			return "", "", errors.New("no se pudieron descifrar las credenciales de Google")
		}
		var out struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		}
		err = s.svc.post(ctx, s.svc.Ads["google"]+"/v1/youtube/post", 35*time.Minute, map[string]any{
			"credentials": json.RawMessage(creds), "path": it.Video, "title": title, "description": caption, "tags": tags, "privacy": "public",
		}, &out)
		return out.ID, out.URL, err
	case "instagram", "facebook":
		accts, err := s.store.AdAccounts(ctx, tenantID)
		if err != nil {
			return "", "", err
		}
		acct, err := pickAccount(accts, "meta", nil)
		if err != nil {
			return "", "", errors.New("conecta la cuenta de Meta (página de Facebook e Instagram) en Clientes → Cuentas")
		}
		creds, err := s.sealer.Open(acct.CredentialsEnc)
		if err != nil {
			return "", "", errors.New("no se pudieron descifrar las credenciales de Meta")
		}
		var out struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		}
		err = s.svc.post(ctx, s.svc.Ads["meta"]+"/v1/"+network+"/reel", 35*time.Minute, map[string]any{
			"credentials": json.RawMessage(creds), "account": map[string]any{"external_id": acct.ExternalID, "config": json.RawMessage(acct.Config)},
			"path": it.Video, "caption": caption, "title": title,
		}, &out)
		return out.ID, out.URL, err
	}
	return "", "", fmt.Errorf("%s todavía no está disponible", networkName(network))
}

// queue devuelve los próximos videos sin publicar en esa red, del más antiguo al más nuevo.
// Solo usa campañas aprobadas por una persona (o tandas creadas para redes) y salta los que
// fallaron 2 veces o el usuario excluyó.
func (s *Social) queue(ctx context.Context, tenantID, network string, limit int) ([]socialItem, error) {
	rows, err := s.store.db.Query(ctx, `
		SELECT cr.id, c.id, c.name, cr.script, cr.videos, c.landing_url
		FROM creatives cr JOIN campaigns c ON c.id = cr.campaign_id
		WHERE c.tenant_id = $1 AND cr.approved AND NOT cr.excluded AND cr.videos ? '9x16'
		  AND (c.status IN ('approved','publishing','live') OR (c.source = 'social' AND c.status = 'ready'))
		  AND NOT EXISTS (SELECT 1 FROM social_skips k WHERE k.tenant_id = $1 AND k.creative_id = cr.id)
		  AND NOT EXISTS (SELECT 1 FROM social_posts p WHERE p.creative_id = cr.id AND p.network = $2 AND p.status IN ('published','publishing'))
		  AND (SELECT count(*) FROM social_posts p WHERE p.creative_id = cr.id AND p.network = $2 AND p.status = 'failed') < 2
		ORDER BY c.created_at, cr.variant
		LIMIT $3`, tenantID, network, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []socialItem
	for rows.Next() {
		var it socialItem
		var script, videos []byte
		if err := rows.Scan(&it.CreativeID, &it.CampaignID, &it.CampaignName, &script, &videos, &it.landing); err != nil {
			return nil, err
		}
		json.Unmarshal(script, &it.script)
		var vids map[string]VideoFile
		json.Unmarshal(videos, &vids)
		v := vids["9x16"]
		it.Video, it.Thumbnail, it.DurationS = v.Path, v.Thumbnail, v.DurationS
		it.Headline = it.script.Headline
		out = append(out, it)
	}
	return out, rows.Err()
}

// ensureContent crea una tanda de videos para redes cuando quedan pocos por publicar.
func (s *Social) ensureContent(ctx context.Context, tenantID string, cfg SocialConfig) error {
	network := ""
	for _, n := range cfg.Networks {
		if socialReady[n] {
			network = n
			break
		}
	}
	if network == "" {
		return nil
	}
	left, err := s.queue(ctx, tenantID, network, SocialMaxPerDay)
	if err != nil || len(left) >= SocialMaxPerDay {
		return err
	}
	// Una tanda a la vez, y como mucho una cada 12 h (por si la generación falla).
	var recent bool
	s.store.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM campaigns WHERE tenant_id=$1 AND source='social'
		AND (status IN ('queued','generating','rendering') OR created_at > now() - interval '12 hours'))`, tenantID).Scan(&recent)
	if recent {
		return nil
	}
	camp, err := s.socialCampaign(ctx, tenantID)
	if err != nil {
		return err
	}
	if err := s.store.CreateCampaign(ctx, camp); err != nil {
		return err
	}
	s.store.db.Exec(ctx, `UPDATE campaigns SET source='social' WHERE id=$1`, camp.ID)
	s.store.LogEvent(ctx, camp.ID, "social_batch", map[string]any{"variants": camp.Variants})
	slog.Info("social: nueva tanda de videos", "tenant", tenantID, "campaign", camp.ID)
	return nil
}

// socialCampaign arma una tanda de videos (sin plataformas de anuncios) a partir del piloto
// automático o de la última campaña del cliente.
func (s *Social) socialCampaign(ctx context.Context, tenantID string) (*Campaign, error) {
	var base *Campaign
	if cs, err := s.store.ListCampaigns(ctx, tenantID); err == nil {
		for _, c := range cs {
			if c.Source != "social" && c.Status != "failed" && c.Status != "rejected" {
				base = c
				break
			}
		}
	}
	var ap AutopilotConfig
	var raw []byte
	s.store.db.QueryRow(ctx, `SELECT autopilot FROM tenants WHERE id=$1`, tenantID).Scan(&raw)
	json.Unmarshal(raw, &ap)

	brief := map[string]any{}
	camp := &Campaign{TenantID: tenantID, Variants: 4, AgeMin: 18, Currency: "USD", Language: "es", Goal: "clicks", CreativeMode: "ai",
		// Se valida con las reglas de Google (YouTube); no se publica como anuncio (termina en "ready").
		Platforms: []string{"google"}}
	switch {
	case strings.TrimSpace(ap.Brief) != "":
		brief["brief"] = ap.Brief
		camp.Countries, camp.LandingURL = ap.Countries, ap.LandingURL
		if ap.Language != "" {
			camp.Language = ap.Language
		}
		if ap.VideoMode == "mix" {
			camp.CreativeMode = "mix"
		}
	case base != nil:
		json.Unmarshal(base.Brief, &brief)
		camp.Countries, camp.LandingURL, camp.Language, camp.AgeMin = base.Countries, base.LandingURL, base.Language, max(base.AgeMin, 18)
	default:
		return nil, errors.New("crea primero una campaña (o configura el piloto automático) para que la IA sepa qué comunicar")
	}
	if len(camp.Countries) == 0 {
		return nil, errors.New("faltan los países del cliente")
	}
	brief["nota"] = "Videos para redes sociales orgánicas (Reels, Shorts, TikTok): gancho fuerte en los 2 primeros segundos, tono nativo de la red, que no parezca un anuncio. Usa ángulos distintos a los ya usados."
	camp.Brief, _ = json.Marshal(brief)
	camp.Name = "Redes · " + time.Now().Format("2006-01-02")
	return camp, nil
}

func networkName(n string) string {
	return map[string]string{"youtube": "YouTube Shorts", "instagram": "Instagram Reels", "facebook": "Facebook Reels", "tiktok": "TikTok", "linkedin": "LinkedIn"}[n]
}

// socialText arma título, descripción y etiquetas para la red.
func socialText(sc Script, landing, hashtags, network string) (title, caption string, tags []string) {
	title = strings.TrimSpace(sc.Headline)
	if title == "" {
		title = strings.TrimSpace(sc.Angle)
	}
	if network == "youtube" {
		title = truncRunes(title, 90) + " #Shorts"
	}
	var tagList []string
	add := func(t string) {
		t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#"))
		t = strings.ReplaceAll(t, " ", "")
		if t != "" && !slices.ContainsFunc(tagList, func(x string) bool { return strings.EqualFold(x, t) }) && len(tagList) < 8 {
			tagList = append(tagList, t)
		}
	}
	for _, t := range strings.FieldsFunc(hashtags, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' }) {
		add(t)
	}
	for _, t := range sc.Hashtags {
		add(t)
	}
	var parts []string
	if t := strings.TrimSpace(sc.PrimaryText); t != "" {
		parts = append(parts, t)
	}
	if link := utmLink(landing, network); link != "" {
		cta := strings.TrimSpace(sc.CTA)
		if cta == "" {
			cta = "Más información"
		}
		parts = append(parts, cta+" 👉 "+link)
	}
	if d := strings.TrimSpace(sc.Disclaimer); d != "" {
		parts = append(parts, d)
	}
	if len(tagList) > 0 {
		hs := make([]string, len(tagList))
		for i, t := range tagList {
			hs[i] = "#" + t
		}
		parts = append(parts, strings.Join(hs, " "))
	}
	return title, strings.Join(parts, "\n\n"), tagList
}

func utmLink(landing, network string) string {
	u, err := url.Parse(strings.TrimSpace(landing))
	if err != nil || u.Host == "" {
		return ""
	}
	q := u.Query()
	q.Set("utm_source", network)
	q.Set("utm_medium", "organic")
	q.Set("utm_campaign", "zentrix-social")
	u.RawQuery = q.Encode()
	return u.String()
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// ───────────────────────── API ─────────────────────────

func loadSocialConfig(ctx context.Context, st *Store, tenantID string) (SocialConfig, error) {
	var raw []byte
	if err := st.db.QueryRow(ctx, `SELECT social FROM tenants WHERE id=$1`, tenantID).Scan(&raw); err != nil {
		return SocialConfig{}, ErrNotFound
	}
	cfg := SocialConfig{AutoGenerate: true}
	if len(raw) > 2 {
		json.Unmarshal(raw, &cfg)
	}
	cfg.Normalize()
	return cfg, nil
}

func (a *API) socialOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := a.store.db.Query(ctx, `SELECT t.id, t.name, t.kind, t.brand, t.social,
		(SELECT count(*) FROM social_posts p WHERE p.tenant_id=t.id AND p.status='published'),
		(SELECT max(published_at) FROM social_posts p WHERE p.tenant_id=t.id AND p.status='published')
		FROM tenants t ORDER BY t.name`)
	if err != nil {
		storeErr(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, kind string
		var brand, raw []byte
		var published int
		var last *time.Time
		if rows.Scan(&id, &name, &kind, &brand, &raw, &published, &last) != nil {
			continue
		}
		var cfg SocialConfig
		json.Unmarshal(raw, &cfg)
		cfg.Normalize()
		out = append(out, map[string]any{"id": id, "name": name, "kind": kind, "brand": json.RawMessage(brand), "enabled": cfg.Enabled,
			"networks": cfg.Networks, "slots": cfg.Slots, "published": published, "last_published_at": last})
	}
	writeJSON(w, 200, map[string]any{"tenants": out})
}

func (a *API) getSocial(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tenantID := r.PathValue("id")
	t, err := a.store.GetTenant(ctx, tenantID)
	if err != nil {
		storeErr(w, err)
		return
	}
	cfg, _ := loadSocialConfig(ctx, a.store, tenantID)
	loc, _ := time.LoadLocation(cfg.Timezone)

	// Estado de conexión por red.
	accts, _ := a.store.AdAccounts(ctx, tenantID)
	networks := []map[string]any{}
	for _, n := range SocialNetworks {
		st := map[string]any{"id": n, "name": networkName(n), "ready": socialReady[n], "enabled": slices.Contains(cfg.Networks, n)}
		switch n {
		case "youtube":
			if acct, err := pickAccount(accts, "google", nil); err == nil {
				st["connected"], st["account"] = true, accountName(acct)
			} else {
				st["connected"], st["note"] = false, "Conecta la cuenta de Google del canal en Clientes → Cuentas"
			}
		case "instagram", "facebook":
			acct, err := pickAccount(accts, "meta", nil)
			if err != nil {
				st["connected"], st["note"] = false, "Conecta la cuenta de Meta (página e Instagram) en Clientes → Cuentas"
				break
			}
			var mc map[string]any
			json.Unmarshal(acct.Config, &mc)
			key := "page_id"
			if n == "instagram" {
				key = "instagram_user_id"
			}
			if v, _ := mc[key].(string); v == "" {
				st["connected"] = false
				if n == "instagram" {
					st["note"] = "La cuenta de Meta no tiene Instagram profesional vinculado a la página"
				} else {
					st["note"] = "La cuenta de Meta no tiene página de Facebook"
				}
				break
			}
			st["connected"], st["account"] = true, accountName(acct)
		case "tiktok":
			st["note"] = "Pendiente de que TikTok apruebe la app de ZENTRIX"
		case "linkedin":
			st["note"] = "Pendiente de que LinkedIn apruebe el acceso a páginas de empresa"
		}
		networks = append(networks, st)
	}

	// Próximos videos (de la primera red activa lista).
	queueNet := "youtube"
	for _, n := range cfg.Networks {
		if socialReady[n] {
			queueNet = n
			break
		}
	}
	items, _ := a.social.queue(ctx, tenantID, queueNet, 12)
	if items == nil {
		items = []socialItem{}
	}
	// Horarios de los próximos turnos.
	now := time.Now().In(loc)
	var upcoming []time.Time
	for d := 0; d < 7 && len(upcoming) < len(items) && len(upcoming) < 12; d++ {
		day := now.AddDate(0, 0, d).Format("2006-01-02")
		for _, sl := range cfg.Slots {
			at, err := time.ParseInLocation("2006-01-02 15:04", day+" "+sl, loc)
			if err != nil || at.Before(now) {
				continue
			}
			var taken bool
			a.store.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social_posts WHERE tenant_id=$1 AND network=$2 AND slot=$3)`, tenantID, queueNet, day+" "+sl).Scan(&taken)
			if !taken {
				upcoming = append(upcoming, at)
			}
		}
	}
	queue := []map[string]any{}
	for i, it := range items {
		q := map[string]any{"creative_id": it.CreativeID, "campaign_id": it.CampaignID, "campaign_name": it.CampaignName, "headline": it.Headline,
			"video": it.Video, "thumbnail": it.Thumbnail, "duration_s": it.DurationS}
		if i < len(upcoming) {
			q["scheduled_for"] = upcoming[i]
		}
		queue = append(queue, q)
	}

	posts := []SocialPost{}
	rows, err := a.store.db.Query(ctx, `SELECT p.id, p.network, p.creative_id, p.campaign_id, p.slot, p.title, p.caption, p.status, p.external_id, p.url, p.error, p.created_at, p.published_at,
		COALESCE(cr.videos->'9x16'->>'thumbnail', '')
		FROM social_posts p LEFT JOIN creatives cr ON cr.id = p.creative_id WHERE p.tenant_id=$1 ORDER BY p.created_at DESC LIMIT 60`, tenantID)
	if err == nil {
		for rows.Next() {
			var p SocialPost
			if rows.Scan(&p.ID, &p.Network, &p.CreativeID, &p.CampaignID, &p.Slot, &p.Title, &p.Caption, &p.Status, &p.ExternalID, &p.URL, &p.Error, &p.CreatedAt, &p.PublishedAt, &p.Thumbnail) == nil {
				posts = append(posts, p)
			}
		}
		rows.Close()
	}

	var generating bool
	a.store.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM campaigns WHERE tenant_id=$1 AND source='social' AND status IN ('queued','generating','rendering'))`, tenantID).Scan(&generating)
	_, baseErr := a.social.socialCampaign(ctx, tenantID)
	canGenerate := ""
	if baseErr != nil {
		canGenerate = baseErr.Error()
	}
	writeJSON(w, 200, map[string]any{
		"tenant": t, "config": cfg, "networks": networks, "queue": queue, "posts": posts,
		"today": a.social.countToday(ctx, tenantID, queueNet, loc), "max_per_day": SocialMaxPerDay,
		"generating": generating, "generate_blocked": canGenerate,
	})
}

func (a *API) putSocial(w http.ResponseWriter, r *http.Request) {
	var cfg SocialConfig
	if !decode(w, r, &cfg) {
		return
	}
	if err := cfg.Normalize(); err != nil {
		writeErr(w, 400, err)
		return
	}
	b, _ := json.Marshal(cfg)
	tag, err := a.store.db.Exec(r.Context(), `UPDATE tenants SET social=$2 WHERE id=$1`, r.PathValue("id"), b)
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

// socialPublishNow publica ya el siguiente video (cuenta dentro del máximo diario).
func (a *API) socialPublishNow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tenantID := r.PathValue("id")
	cfg, err := loadSocialConfig(ctx, a.store, tenantID)
	if err != nil {
		storeErr(w, err)
		return
	}
	var in struct {
		Network string `json:"network"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
	if in.Network == "" {
		in.Network = "youtube"
	}
	loc, _ := time.LoadLocation(cfg.Timezone)
	if a.social.countToday(ctx, tenantID, in.Network, loc) >= SocialMaxPerDay {
		writeErr(w, 409, fmt.Errorf("hoy ya se publicaron %d videos en %s (máximo diario)", SocialMaxPerDay, networkName(in.Network)))
		return
	}
	p, err := a.social.Publish(ctx, tenantID, in.Network, "manual "+time.Now().In(loc).Format("2006-01-02 15:04:05"), cfg)
	if err != nil {
		code := 400
		if errors.Is(err, errBusy) {
			code = 409
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, 202, p)
}

func (a *API) socialSkip(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tenantID, crID := r.PathValue("id"), r.PathValue("crid")
	var in struct {
		Skip bool `json:"skip"`
	}
	if !decode(w, r, &in) {
		return
	}
	var err error
	if in.Skip {
		_, err = a.store.db.Exec(ctx, `INSERT INTO social_skips(tenant_id, creative_id)
			SELECT $1, cr.id FROM creatives cr JOIN campaigns c ON c.id=cr.campaign_id WHERE cr.id=$2 AND c.tenant_id=$1
			ON CONFLICT DO NOTHING`, tenantID, crID)
	} else {
		_, err = a.store.db.Exec(ctx, `DELETE FROM social_skips WHERE tenant_id=$1 AND creative_id=$2`, tenantID, crID)
	}
	if err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"skip": in.Skip})
}

// socialGenerate crea ya una tanda de videos para redes.
func (a *API) socialGenerate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tenantID := r.PathValue("id")
	var running bool
	a.store.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM campaigns WHERE tenant_id=$1 AND source='social' AND status IN ('queued','generating','rendering'))`, tenantID).Scan(&running)
	if running {
		writeErr(w, 409, errors.New("ya se están creando videos para redes; espera a que terminen"))
		return
	}
	camp, err := a.social.socialCampaign(ctx, tenantID)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := a.store.CreateCampaign(ctx, camp); err != nil {
		storeErr(w, err)
		return
	}
	a.store.db.Exec(ctx, `UPDATE campaigns SET source='social' WHERE id=$1`, camp.ID)
	a.store.LogEvent(ctx, camp.ID, "social_batch", map[string]any{"variants": camp.Variants, "manual": true})
	writeJSON(w, 201, map[string]string{"campaign_id": camp.ID})
}
