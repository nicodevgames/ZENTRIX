package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Services agrupa las URLs de los microservicios.
type Services struct {
	Compliance    string
	CreativeAI    string
	VideoRenderer string
	Ads           map[string]string // plataforma -> URL del conector real
	Sandbox       map[string]string // plataforma -> URL del conector de prueba
	http          *http.Client
}

func (s *Services) post(ctx context.Context, url string, timeout time.Duration, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// Reintenta solo errores de conexión (servicio reiniciando); nunca respuestas HTTP,
	// para no duplicar operaciones como publicar anuncios.
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err = s.http.Do(req)
		if err == nil {
			break
		}
		var opErr *net.OpError
		if attempt >= 10 || !errors.As(err, &opErr) || opErr.Op != "dial" {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(2 * time.Second):
		}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s -> HTTP %d: %s", url, resp.StatusCode, truncate(safeErrorBody(raw), 600))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ---------- contratos ----------

type Scene struct {
	Text       string   `json:"text"`
	Visual     string   `json:"visual"`
	StockQuery string   `json:"stock_query,omitempty"` // palabras clave en inglés para buscar clips de stock
	DurationS  float64  `json:"duration_s"`
	ClipID     string   `json:"clip_id"`        // clip de la biblioteca elegido por la IA ("" = stock)
	Clip       *ClipRef `json:"clip,omitempty"` // resuelto por el orquestador para el render
}

// ClipRef: tramo de un video propio del cliente.
type ClipRef struct {
	Path      string  `json:"path"`
	StartS    float64 `json:"start_s"`
	DurationS float64 `json:"duration_s"`
}

// Script es lo que genera creative-ai por cada variante.
type Script struct {
	Angle       string   `json:"angle"`
	Headline    string   `json:"headline"`
	PrimaryText string   `json:"primary_text"`
	Description string   `json:"description"`
	Voiceover   string   `json:"voiceover"`
	CTA         string   `json:"cta"`
	Disclaimer  string   `json:"disclaimer"`
	Scenes      []Scene  `json:"scenes"`
	Hashtags    []string `json:"hashtags"`
	SourceAsset string   `json:"source_asset,omitempty"` // modo "own": video propio que se publica tal cual
}

type ScriptsRequest struct {
	Kind                string              `json:"kind"`
	Brand               json.RawMessage     `json:"brand"`
	Brief               json.RawMessage     `json:"brief"`
	Language            string              `json:"language"`
	Countries           []string            `json:"countries"`
	Variants            int                 `json:"variants"`
	AgeMin              int                 `json:"age_min"`
	RequiredDisclaimers map[string][]string `json:"required_disclaimers"`
	LandingURL          string              `json:"landing_url"`
	AnthropicAPIKey     string              `json:"anthropic_api_key,omitempty"`
	Goal                string              `json:"goal"`
	Insights            *Insights           `json:"insights,omitempty"`
	Mode                string              `json:"mode"`                 // ai | mix | own
	Library             []LibraryClipInfo   `json:"library,omitempty"`    // mix: clips disponibles
	OwnVideos           []OwnVideoInfo      `json:"own_videos,omitempty"` // own: un anuncio por video
}

type LibraryClipInfo struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	DurationS   float64  `json:"duration_s"`
	Orientation string   `json:"orientation"`
}

type OwnVideoInfo struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	DurationS   float64 `json:"duration_s"`
}

type ScriptsResponse struct {
	Variants []Script `json:"variants"`
}

type ReviseRequest struct {
	Script              Script              `json:"script"`
	Violations          []Violation         `json:"violations"`
	Language            string              `json:"language"`
	AgeMin              int                 `json:"age_min"`
	RequiredDisclaimers map[string][]string `json:"required_disclaimers"`
	AnthropicAPIKey     string              `json:"anthropic_api_key,omitempty"`
}

type ComplianceTenant struct {
	Licenses               []ComplianceLicense `json:"licenses"`
	PlatformCertifications map[string][]string `json:"platform_certifications"`
}

type ComplianceLicense struct {
	Jurisdiction string     `json:"jurisdiction"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
}

type ComplianceCreative struct {
	Headline    string   `json:"headline"`
	PrimaryText string   `json:"primary_text"`
	Voiceover   string   `json:"voiceover"`
	Scenes      []string `json:"scenes"`
	CTA         string   `json:"cta"`
	Disclaimer  string   `json:"disclaimer"`
}

type ComplianceRequest struct {
	Kind      string              `json:"kind"`
	Tenant    ComplianceTenant    `json:"tenant"`
	Countries []string            `json:"countries"`
	Platforms []string            `json:"platforms"`
	Creative  *ComplianceCreative `json:"creative,omitempty"`
	AgeMin    int                 `json:"age_min"`
}

type Violation struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}

type ComplianceResponse struct {
	Approved            bool                `json:"approved"`
	Violations          []Violation         `json:"violations"`
	RequiredAgeMin      int                 `json:"required_age_min"`
	RequiredDisclaimers map[string][]string `json:"required_disclaimers"`
	RulesVersion        string              `json:"rules_version"`
}

type RenderRequest struct {
	JobID      string          `json:"job_id"`
	Script     Script          `json:"script"`
	Brand      json.RawMessage `json:"brand"`
	Formats    []string        `json:"formats"`
	AgeBadge   string          `json:"age_badge"`
	Disclaimer string          `json:"disclaimer"`
	Language   string          `json:"language"`
	TTS        *TTSConfig      `json:"tts,omitempty"`
	PexelsKey  string          `json:"pexels_api_key,omitempty"`
	PixabayKey string          `json:"pixabay_api_key,omitempty"`
}

type TTSConfig struct {
	Provider string `json:"provider"` // elevenlabs
	APIKey   string `json:"api_key"`
	VoiceID  string `json:"voice_id"`
}

// Insights: lo que la IA debe aprender de campañas anteriores del mismo cliente.
type Insights struct {
	Goal    string      `json:"goal"`
	Winners []AngleStat `json:"winners"`
	Losers  []AngleStat `json:"losers"`
	Tested  []string    `json:"tested"`
	// Research: resumen de la última investigación de mercado y competencia.
	Research string `json:"research,omitempty"`
}

type VideoFile struct {
	Path      string  `json:"path"`
	Thumbnail string  `json:"thumbnail"`
	DurationS float64 `json:"duration_s"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
}

type RenderResponse struct {
	Videos map[string]VideoFile `json:"videos"`
}

type PublishCreative struct {
	CreativeID  string               `json:"creative_id"`
	Headline    string               `json:"headline"`
	PrimaryText string               `json:"primary_text"`
	Description string               `json:"description"`
	CTA         string               `json:"cta"`
	Videos      map[string]VideoFile `json:"videos"`
}

type PublishCampaign struct {
	Name             string   `json:"name"`
	Countries        []string `json:"countries"`
	AgeMin           int      `json:"age_min"`
	DailyBudgetCents int64    `json:"daily_budget_cents"`
	Currency         string   `json:"currency"`
	LandingURL       string   `json:"landing_url"`
	Language         string   `json:"language"`
	Activate         bool     `json:"activate"`
	Goal             string   `json:"goal"`
}

type AccountRef struct {
	ExternalID string          `json:"external_id"`
	Config     json.RawMessage `json:"config"`
}

type PublishRequest struct {
	Credentials json.RawMessage   `json:"credentials"`
	Account     AccountRef        `json:"account"`
	Campaign    PublishCampaign   `json:"campaign"`
	Creatives   []PublishCreative `json:"creatives"`
	Audience    *CampaignAudience `json:"audience,omitempty"`
}

type PublishedAd struct {
	CreativeID  string            `json:"creative_id"`
	ExternalIDs map[string]string `json:"external_ids"`
	Status      string            `json:"status"`
}

type PublishResponse struct {
	CampaignExternalIDs map[string]string `json:"campaign_external_ids"`
	Ads                 []PublishedAd     `json:"ads"`
	Warnings            []string          `json:"warnings"`
}

type AdRef struct {
	CreativeID  string            `json:"creative_id"`
	ExternalIDs map[string]string `json:"external_ids"`
}

type InsightsRequest struct {
	Credentials json.RawMessage `json:"credentials"`
	Account     AccountRef      `json:"account"`
	Ads         []AdRef         `json:"ads"`
	DatePreset  string          `json:"date_preset"`
}

type AdMetrics struct {
	Impressions int64   `json:"impressions"`
	Clicks      int64   `json:"clicks"`
	SpendMicros int64   `json:"spend_micros"`
	Conversions float64 `json:"conversions"`
	VideoViews  int64   `json:"video_views"`
}

type InsightsResponse struct {
	Metrics map[string]AdMetrics `json:"metrics"` // creative_id -> métricas
}

type StatusRequest struct {
	Credentials json.RawMessage `json:"credentials"`
	Account     AccountRef      `json:"account"`
	Ads         []AdRef         `json:"ads"`
	Status      string          `json:"status"` // ACTIVE | PAUSED
}

// AdsURL devuelve el conector según el modo. Lo publicado en modo prueba siempre
// se gestiona con el sandbox, aunque después se cambie a modo real.
func (s *Services) AdsURL(sandbox bool, platform string) (string, bool) {
	m := s.Ads
	if sandbox {
		m = s.Sandbox
	}
	u, ok := m[platform]
	return u, ok
}

// isSandboxPub indica si una publicación se hizo en modo prueba.
func isSandboxPub(ext json.RawMessage) bool {
	var m map[string]string
	json.Unmarshal(ext, &m)
	return m["_sandbox"] == "1"
}

// ---------- biblioteca: contratos con video-renderer y creative-ai ----------

type SegmentRequest struct {
	AssetID  string `json:"asset_id"`
	TenantID string `json:"tenant_id"`
	Path     string `json:"path"`
}

type SegmentClip struct {
	StartS    float64 `json:"start_s"`
	DurationS float64 `json:"duration_s"`
	Thumbnail string  `json:"thumbnail"`
}

type SegmentResponse struct {
	DurationS float64       `json:"duration_s"`
	Width     int           `json:"width"`
	Height    int           `json:"height"`
	Thumbnail string        `json:"thumbnail"`
	Clips     []SegmentClip `json:"clips"`
}

type DescribeRequest struct {
	AnthropicAPIKey string            `json:"anthropic_api_key,omitempty"`
	Filename        string            `json:"filename"`
	Clips           []DescribeClipReq `json:"clips"`
}

type DescribeClipReq struct {
	ID        string `json:"id"`
	Thumbnail string `json:"thumbnail"`
}

type DescribeResponse struct {
	Summary string `json:"summary"`
	Clips   []struct {
		ID          string   `json:"id"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
	} `json:"clips"`
}

type RenderOwnRequest struct {
	JobID      string   `json:"job_id"`
	Path       string   `json:"path"`
	Formats    []string `json:"formats"`
	AgeBadge   string   `json:"age_badge"`
	Disclaimer string   `json:"disclaimer"`
}

func orientation(w, h int) string {
	switch {
	case w == 0 || h == 0:
		return "desconocida"
	case float64(w)/float64(h) > 1.15:
		return "horizontal"
	case float64(h)/float64(w) > 1.15:
		return "vertical"
	}
	return "cuadrado"
}

// safeErrorBody evita que un error de validación (HTTP 422 de FastAPI) repita los datos
// enviados, que pueden incluir tokens: se conserva solo el campo y el mensaje.
func safeErrorBody(raw []byte) string {
	var body struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(raw, &body) != nil || len(body.Detail) == 0 {
		return string(raw)
	}
	var items []struct {
		Loc []any  `json:"loc"`
		Msg string `json:"msg"`
	}
	if json.Unmarshal(body.Detail, &items) == nil && len(items) > 0 {
		parts := make([]string, 0, len(items))
		for _, it := range items {
			loc := make([]string, 0, len(it.Loc))
			for _, l := range it.Loc {
				loc = append(loc, fmt.Sprint(l))
			}
			parts = append(parts, strings.Join(loc, ".")+": "+it.Msg)
		}
		return "datos inválidos: " + strings.Join(parts, "; ")
	}
	var msg string
	if json.Unmarshal(body.Detail, &msg) == nil {
		return msg
	}
	return string(raw)
}
