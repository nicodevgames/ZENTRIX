package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Pipeline: brief -> guiones (IA) -> compliance (con auto-corrección) -> render de videos
// -> revisión humana o publicación automática en Meta / Google Ads.
type Pipeline struct {
	store       *Store
	svc         *Services
	sealer      *Sealer
	maxRevision int
	formats     []string
	workers     int
}

func (p *Pipeline) Run(ctx context.Context) {
	sem := make(chan struct{}, p.workers)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		for _, step := range []struct {
			from, to string
			fn       func(context.Context, *Campaign) error
		}{
			{"queued", "generating", p.produce},
			{"approved", "publishing", p.publish},
		} {
			for {
				select {
				case sem <- struct{}{}:
				case <-ctx.Done():
					return
				}
				c, err := p.store.ClaimCampaign(ctx, step.from, step.to)
				if err != nil {
					<-sem
					if !errors.Is(err, ErrNotFound) {
						slog.Error("claim", "err", err)
					}
					break
				}
				go func(c *Campaign, fn func(context.Context, *Campaign) error) {
					defer func() { <-sem }()
					defer func() {
						if r := recover(); r != nil {
							p.fail(ctx, c, fmt.Errorf("panic: %v", r))
						}
					}()
					if err := fn(ctx, c); err != nil {
						p.fail(ctx, c, err)
					}
				}(c, step.fn)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *Pipeline) fail(ctx context.Context, c *Campaign, err error) {
	slog.Error("campaña falló", "campaign", c.ID, "err", err)
	p.store.SetCampaignStatus(ctx, c.ID, "failed", err.Error())
	p.store.LogEvent(ctx, c.ID, "failed", map[string]string{"error": err.Error()})
}

// complianceTenant arma la información regulatoria del operador.
func (p *Pipeline) complianceTenant(ctx context.Context, c *Campaign) (ComplianceTenant, []AdAccount, error) {
	tenantID := c.TenantID
	lics, err := p.store.Licenses(ctx, tenantID)
	if err != nil {
		return ComplianceTenant{}, nil, err
	}
	accts, err := p.store.AdAccounts(ctx, tenantID)
	if err != nil {
		return ComplianceTenant{}, nil, err
	}
	ct := ComplianceTenant{PlatformCertifications: map[string][]string{}}
	for _, l := range lics {
		ct.Licenses = append(ct.Licenses, ComplianceLicense{Jurisdiction: l.Jurisdiction, ExpiresAt: l.ExpiresAt})
	}
	// Certificaciones de juego: las de la cuenta que usará la campaña en cada plataforma.
	for _, platform := range c.Platforms {
		if a, err := pickAccount(accts, platform, c.AdAccountIDs); err == nil {
			ct.PlatformCertifications[platform] = a.CertifiedCountries
		}
	}
	return ct, accts, nil
}

func (p *Pipeline) precheck(ctx context.Context, c *Campaign) (*ComplianceResponse, ComplianceTenant, []AdAccount, error) {
	ct, accts, err := p.complianceTenant(ctx, c)
	if err != nil {
		return nil, ct, nil, err
	}
	kind := "operator"
	if t, err := p.store.GetTenant(ctx, c.TenantID); err == nil {
		kind = t.Kind
	}
	var pre ComplianceResponse
	err = p.svc.post(ctx, p.svc.Compliance+"/v1/check", 15*time.Second, ComplianceRequest{
		Kind: kind, Tenant: ct, Countries: c.Countries, Platforms: c.Platforms, AgeMin: c.AgeMin,
	}, &pre)
	return &pre, ct, accts, err
}

func toComplianceCreative(s Script) *ComplianceCreative {
	scenes := make([]string, len(s.Scenes))
	for i, sc := range s.Scenes {
		scenes[i] = sc.Text + " " + sc.Visual
	}
	return &ComplianceCreative{Headline: s.Headline, PrimaryText: s.PrimaryText, Voiceover: s.Voiceover, Scenes: scenes, CTA: s.CTA, Disclaimer: s.Disclaimer}
}

func blocking(vs []Violation) []Violation {
	var out []Violation
	for _, v := range vs {
		if v.Severity == "block" {
			out = append(out, v)
		}
	}
	return out
}

// produce genera guiones, los valida, los corrige y renderiza los videos.
func (p *Pipeline) produce(ctx context.Context, c *Campaign) error {
	p.store.LogEvent(ctx, c.ID, "started", nil)

	pre, ct, accts, err := p.precheck(ctx, c)
	if err != nil {
		return fmt.Errorf("compliance: %w", err)
	}
	// Si ninguna plataforma tiene una cuenta utilizable, se avisa ya (sin gastar IA ni render).
	var accErrs []string
	for _, platform := range c.Platforms {
		if _, err := pickAccount(accts, platform, c.AdAccountIDs); err != nil {
			accErrs = append(accErrs, err.Error())
		}
	}
	if len(accErrs) == len(c.Platforms) && len(accErrs) > 0 {
		return errors.New(strings.Join(accErrs, "; "))
	}
	// La edad mínima de segmentación nunca baja de lo que exige la jurisdicción más estricta.
	ageMin := max(c.AgeMin, pre.RequiredAgeMin)
	if !pre.Approved {
		// Edad baja se corrige sola; lo demás (licencias, certificaciones) bloquea.
		var hard []Violation
		for _, v := range blocking(pre.Violations) {
			if v.Code != "AGE_TOO_LOW" {
				hard = append(hard, v)
			}
		}
		if len(hard) > 0 {
			p.store.LogEvent(ctx, c.ID, "rejected", pre)
			return p.store.SetCampaignStatus(ctx, c.ID, "rejected", summarize(hard))
		}
	}
	if ageMin != c.AgeMin {
		p.store.db.Exec(ctx, `UPDATE campaigns SET age_min=$2 WHERE id=$1`, c.ID, ageMin)
		p.store.LogEvent(ctx, c.ID, "age_min_raised", map[string]int{"from": c.AgeMin, "to": ageMin})
		c.AgeMin = ageMin
	}

	tenant, err := p.store.GetTenant(ctx, c.TenantID)
	if err != nil {
		return err
	}

	// 1. Guiones con IA (con la clave de Claude guardada en Ajustes, si existe).
	claudeKey := p.setting(ctx, SettingAnthropicKey)
	insights := p.insights(ctx, c)
	if insights != nil && len(insights.Winners)+len(insights.Losers) > 0 {
		p.store.LogEvent(ctx, c.ID, "learning_applied", map[string]int{"winners": len(insights.Winners), "losers": len(insights.Losers)})
	}
	src, err := p.creativeSources(ctx, c)
	if err != nil {
		return err
	}
	variants := c.Variants
	if src.mode == "own" {
		variants = len(src.own)
	}
	var scripts ScriptsResponse
	err = p.svc.post(ctx, p.svc.CreativeAI+"/v1/scripts", 10*time.Minute, ScriptsRequest{
		Kind: tenant.Kind, Brand: tenant.Brand, Brief: c.Brief, Language: c.Language, Countries: c.Countries, Variants: variants,
		AgeMin: ageMin, RequiredDisclaimers: pre.RequiredDisclaimers, LandingURL: c.LandingURL, AnthropicAPIKey: claudeKey,
		Goal: goalOr(c.Goal), Insights: insights, Mode: src.mode, Library: src.libraryInfo(), OwnVideos: src.ownInfo(),
	}, &scripts)
	if err != nil {
		return fmt.Errorf("creative-ai: %w", err)
	}
	if len(scripts.Variants) == 0 {
		return errors.New("creative-ai no devolvió variantes")
	}
	if src.mode == "own" && len(scripts.Variants) > len(src.own) {
		scripts.Variants = scripts.Variants[:len(src.own)]
	}
	p.store.LogEvent(ctx, c.ID, "scripts_generated", map[string]int{"variants": len(scripts.Variants)})

	// 2. Compliance por variante, con bucle de auto-corrección.
	type approvedScript struct {
		creative *Creative
		script   Script
	}
	var approved []approvedScript
	for i, s := range scripts.Variants {
		var res ComplianceResponse
		for attempt := 0; ; attempt++ {
			err := p.svc.post(ctx, p.svc.Compliance+"/v1/check", 15*time.Second, ComplianceRequest{
				Kind: tenant.Kind, Tenant: ct, Countries: c.Countries, Platforms: c.Platforms, AgeMin: ageMin, Creative: toComplianceCreative(s),
			}, &res)
			if err != nil {
				return fmt.Errorf("compliance: %w", err)
			}
			if res.Approved || attempt >= p.maxRevision {
				break
			}
			p.store.LogEvent(ctx, c.ID, "revising_variant", map[string]any{"variant": i, "violations": blocking(res.Violations)})
			var revised Script
			if err := p.svc.post(ctx, p.svc.CreativeAI+"/v1/scripts/revise", 5*time.Minute, ReviseRequest{
				Script: s, Violations: blocking(res.Violations), Language: c.Language, AgeMin: ageMin, RequiredDisclaimers: pre.RequiredDisclaimers, AnthropicAPIKey: claudeKey,
			}, &revised); err != nil {
				return fmt.Errorf("creative-ai revise: %w", err)
			}
			s = revised
		}
		s = src.attach(s, i)
		scriptJSON, _ := json.Marshal(s)
		resJSON, _ := json.Marshal(res)
		cr := &Creative{CampaignID: c.ID, Variant: i, Script: scriptJSON, Compliance: resJSON, Approved: res.Approved}
		if err := p.store.UpsertCreative(ctx, cr); err != nil {
			return err
		}
		if res.Approved {
			approved = append(approved, approvedScript{cr, s})
		}
	}
	if len(approved) == 0 {
		return p.store.SetCampaignStatus(ctx, c.ID, "rejected", "ninguna variante pasó compliance tras las correcciones automáticas")
	}

	// 3. Render de videos en paralelo (todos los formatos por variante).
	p.store.SetCampaignStatus(ctx, c.ID, "rendering", "")
	integ := loadIntegrations(ctx, p.store, p.sealer)
	var tts *TTSConfig
	if integ.ElevenLabsKey != "" {
		tts = &TTSConfig{Provider: "elevenlabs", APIKey: integ.ElevenLabsKey, VoiceID: integ.ElevenLabsVoice}
	}
	disclaimer := approved[0].script.Disclaimer
	var wg sync.WaitGroup
	errs := make(chan error, len(approved))
	for _, a := range approved {
		wg.Add(1)
		go func(a approvedScript) {
			defer wg.Done()
			var rr RenderResponse
			d := a.script.Disclaimer
			if d == "" {
				d = disclaimer
			}
			jobID := fmt.Sprintf("%s/v%d", c.ID, a.creative.Variant)
			var err error
			if own := src.ownByID[a.script.SourceAsset]; own != nil {
				// Video propio: se adapta a cada formato conservando imagen y audio originales.
				err = p.svc.post(ctx, p.svc.VideoRenderer+"/v1/render-own", 30*time.Minute, RenderOwnRequest{
					JobID: jobID, Path: own.Path, Formats: p.formats, AgeBadge: ageBadge(tenant.Kind, ageMin), Disclaimer: ownDisclaimer(tenant.Kind, d),
				}, &rr)
			} else {
				err = p.svc.post(ctx, p.svc.VideoRenderer+"/v1/render", 15*time.Minute, RenderRequest{
					JobID: jobID, Script: a.script, Brand: tenant.Brand,
					Formats: p.formats, AgeBadge: ageBadge(tenant.Kind, ageMin), Disclaimer: d, Language: c.Language,
					TTS: tts, PexelsKey: integ.PexelsKey, PixabayKey: integ.PixabayKey,
				}, &rr)
			}
			if err != nil {
				errs <- fmt.Errorf("render v%d: %w", a.creative.Variant, err)
				return
			}
			a.creative.Videos, _ = json.Marshal(rr.Videos)
			if err := p.store.UpsertCreative(ctx, a.creative); err != nil {
				errs <- err
			}
		}(a)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		return err
	}
	p.store.LogEvent(ctx, c.ID, "videos_rendered", map[string]int{"variants": len(approved)})

	if c.AutoPublish {
		if ok, err := p.store.TransitionCampaign(ctx, c.ID, "rendering", "publishing"); err != nil || !ok {
			return err
		}
		c.Status = "publishing"
		return p.publish(ctx, c)
	}
	if c.Source == "social" {
		// Tanda para redes sociales: no se publica como anuncio; la toma el programador de redes.
		return p.store.SetCampaignStatus(ctx, c.ID, "ready", "")
	}
	return p.store.SetCampaignStatus(ctx, c.ID, "review", "")
}

// publish sube los creativos aprobados a cada plataforma.
func (p *Pipeline) publish(ctx context.Context, c *Campaign) error {
	// Revalidar: las licencias/certificaciones pueden haber cambiado desde la generación.
	pre, _, accts, err := p.precheck(ctx, c)
	if err != nil {
		return fmt.Errorf("compliance: %w", err)
	}
	if !pre.Approved {
		p.store.LogEvent(ctx, c.ID, "rejected", pre)
		return p.store.SetCampaignStatus(ctx, c.ID, "rejected", summarize(blocking(pre.Violations)))
	}
	creatives, err := p.store.Creatives(ctx, c.ID)
	if err != nil {
		return err
	}
	var pcs []PublishCreative
	for _, cr := range creatives {
		if !cr.Approved || cr.Excluded {
			continue
		}
		var s Script
		var vids map[string]VideoFile
		json.Unmarshal(cr.Script, &s)
		json.Unmarshal(cr.Videos, &vids)
		if len(vids) == 0 {
			continue
		}
		pcs = append(pcs, PublishCreative{CreativeID: cr.ID, Headline: s.Headline, PrimaryText: s.PrimaryText, Description: s.Description, CTA: s.CTA, Videos: vids})
	}
	if len(pcs) == 0 {
		return errors.New("no hay creativos aprobados con video para publicar")
	}
	existing, _ := p.store.Publications(ctx, c.ID)
	already := map[string]bool{}
	for _, pub := range existing {
		already[pub.Platform] = true
	}

	var failures []string
	published := 0
	sandbox := p.store.AdsMode(ctx) == "sandbox"
	for _, platform := range c.Platforms {
		if already[platform] {
			published++
			continue
		}
		url, ok := p.svc.AdsURL(sandbox, platform)
		if !ok {
			failures = append(failures, platform+": conector no configurado")
			continue
		}
		acct, err := pickAccount(accts, platform, c.AdAccountIDs)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		creds, err := p.sealer.Open(acct.CredentialsEnc)
		if err != nil {
			failures = append(failures, platform+": no se pudieron descifrar las credenciales")
			continue
		}
		var aud *CampaignAudience
		if platform == "meta" && (len(c.Audience.CustomAudiences) > 0 || len(c.Audience.ExcludedAudiences) > 0) {
			aud = &c.Audience
		}
		var out PublishResponse
		err = p.svc.post(ctx, url+"/v1/publish", 20*time.Minute, PublishRequest{
			Audience:    aud,
			Credentials: creds,
			Account:     AccountRef{ExternalID: acct.ExternalID, Config: acct.Config},
			Campaign: PublishCampaign{
				Name: c.Name, Countries: c.Countries, AgeMin: c.AgeMin, DailyBudgetCents: c.DailyBudgetCents,
				Currency: c.Currency, LandingURL: c.LandingURL, Language: c.Language, Activate: c.ActivateOnPublish, Goal: goalOr(c.Goal),
			},
			Creatives: pcs,
		}, &out)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", platform, err))
			continue
		}
		if sandbox {
			if out.CampaignExternalIDs == nil {
				out.CampaignExternalIDs = map[string]string{}
			}
			out.CampaignExternalIDs["_sandbox"] = "1"
			for i := range out.Ads {
				if out.Ads[i].ExternalIDs == nil {
					out.Ads[i].ExternalIDs = map[string]string{}
				}
				out.Ads[i].ExternalIDs["_sandbox"] = "1"
			}
		}
		campIDs, _ := json.Marshal(out.CampaignExternalIDs)
		acctID := acct.ID
		p.store.AddPublication(ctx, &Publication{CampaignID: c.ID, Platform: platform, ExternalIDs: campIDs, Status: "campaign", AdAccountID: &acctID})
		for _, ad := range out.Ads {
			ids, _ := json.Marshal(ad.ExternalIDs)
			cid := ad.CreativeID
			p.store.AddPublication(ctx, &Publication{CampaignID: c.ID, CreativeID: &cid, Platform: platform, ExternalIDs: ids, Status: strings.ToLower(ad.Status), AdAccountID: &acctID})
		}
		p.store.LogEvent(ctx, c.ID, "published", map[string]any{"platform": platform, "ads": len(out.Ads), "warnings": out.Warnings, "account": accountName(acct)})
		published++
	}
	if published == 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return p.store.SetCampaignStatus(ctx, c.ID, "live", strings.Join(failures, "; "))
}

func summarize(vs []Violation) string {
	parts := make([]string, 0, len(vs))
	for _, v := range vs {
		parts = append(parts, v.Code+": "+v.Message)
	}
	return strings.Join(parts, "; ")
}

const SettingAnthropicKey = "anthropic_api_key"

// setting devuelve un ajuste descifrado, o "" si no existe.
func (p *Pipeline) setting(ctx context.Context, key string) string {
	enc, _, err := p.store.GetSetting(ctx, key)
	if err != nil {
		return ""
	}
	plain, err := p.sealer.Open(enc)
	if err != nil {
		slog.Error("no se pudo descifrar el ajuste", "key", key, "err", err)
		return ""
	}
	return string(plain)
}

// Los anuncios B2B (herramientas para casinos) no llevan sello de edad.
func ageBadge(kind string, ageMin int) string {
	if kind == "b2b" {
		return ""
	}
	return fmt.Sprintf("%d+", ageMin)
}

// insights resume qué ángulos ganaron y perdieron en las campañas anteriores del cliente.
func (p *Pipeline) insights(ctx context.Context, c *Campaign) *Insights {
	in := &Insights{Goal: goalOr(c.Goal)}
	if r, err := p.store.LatestResearch(ctx, c.TenantID, true); err == nil {
		in.Research = researchBrief(r.Result)
	}
	stats, err := p.store.TenantAngleStats(ctx, c.TenantID, p.store.AdsMode(ctx) == "sandbox")
	if err != nil || len(stats) == 0 {
		if in.Research != "" {
			return in
		}
		return nil
	}
	for _, a := range stats {
		in.Tested = append(in.Tested, a.Angle)
		switch a.Verdict {
		case "winner":
			if len(in.Winners) < 4 {
				in.Winners = append(in.Winners, a)
			}
		case "loser":
			if len(in.Losers) < 4 {
				in.Losers = append(in.Losers, a)
			}
		}
	}
	return in
}

// ---------- origen de los videos: IA, biblioteca propia o videos propios ----------

type creativeSources struct {
	mode     string
	clips    []LibraryClip
	clipByID map[string]*LibraryClip
	own      []*LibraryAsset
	ownByID  map[string]*LibraryAsset
}

const maxLibraryClips = 80

func (p *Pipeline) creativeSources(ctx context.Context, c *Campaign) (*creativeSources, error) {
	src := &creativeSources{mode: modeOr(c.CreativeMode), clipByID: map[string]*LibraryClip{}, ownByID: map[string]*LibraryAsset{}}
	switch src.mode {
	case "mix":
		clips, err := p.store.Clips(ctx, c.TenantID, true)
		if err != nil {
			return nil, err
		}
		if len(clips) == 0 {
			// Sin biblioteca: se hace como siempre, sin bloquear la campaña.
			p.store.LogEvent(ctx, c.ID, "library_empty", nil)
			src.mode = "ai"
			return src, nil
		}
		if len(clips) > maxLibraryClips {
			clips = clips[:maxLibraryClips]
		}
		src.clips = clips
		for i := range src.clips {
			src.clipByID[src.clips[i].ID] = &src.clips[i]
		}
		p.store.LogEvent(ctx, c.ID, "library_used", map[string]int{"clips": len(clips)})
	case "own":
		for _, id := range c.OwnAssets {
			a, err := p.store.GetAsset(ctx, id)
			if err != nil || a.TenantID != c.TenantID {
				return nil, fmt.Errorf("el video %s no existe en la biblioteca del cliente", id)
			}
			if a.Status != "ready" {
				return nil, fmt.Errorf("el video %q todavía no está listo (estado: %s)", a.Filename, a.Status)
			}
			src.own = append(src.own, a)
			src.ownByID[a.ID] = a
		}
		if len(src.own) == 0 {
			return nil, errors.New("elige al menos un video propio para esta campaña")
		}
	}
	return src, nil
}

func (s *creativeSources) libraryInfo() []LibraryClipInfo {
	out := make([]LibraryClipInfo, 0, len(s.clips))
	for _, c := range s.clips {
		out = append(out, LibraryClipInfo{ID: c.ID, Description: c.Description, Tags: c.Tags, DurationS: c.DurationS, Orientation: orientation(c.Width, c.Height)})
	}
	return out
}

func (s *creativeSources) ownInfo() []OwnVideoInfo {
	out := make([]OwnVideoInfo, 0, len(s.own))
	for _, a := range s.own {
		out = append(out, OwnVideoInfo{ID: a.ID, Name: a.Filename, Description: a.Summary, DurationS: a.DurationS})
	}
	return out
}

// attach vincula la variante i con su origen: el video propio (modo own) o los clips
// elegidos por la IA (modo mix). Si la IA no eligió ningún clip válido, se reparten en rotación.
func (s *creativeSources) attach(sc Script, i int) Script {
	switch s.mode {
	case "own":
		if i < len(s.own) {
			sc.SourceAsset = s.own[i].ID
		}
		sc.Scenes = nil
	case "mix":
		used := 0
		for j := range sc.Scenes {
			sc.Scenes[j].Clip = nil
			if c := s.clipByID[sc.Scenes[j].ClipID]; c != nil {
				sc.Scenes[j].Clip = &ClipRef{Path: c.Path, StartS: c.StartS, DurationS: c.DurationS}
				used++
			} else {
				sc.Scenes[j].ClipID = ""
			}
		}
		if used == 0 && len(s.clips) > 0 {
			for j := range sc.Scenes {
				c := s.clips[(i*len(sc.Scenes)+j)%len(s.clips)]
				sc.Scenes[j].ClipID = c.ID
				sc.Scenes[j].Clip = &ClipRef{Path: c.Path, StartS: c.StartS, DurationS: c.DurationS}
			}
		}
	}
	return sc
}

// En videos propios B2B no se agrega franja legal; en casino sí (es obligatoria).
func ownDisclaimer(kind, d string) string {
	if kind == "b2b" {
		return ""
	}
	return d
}
