package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

//go:embed rules.json
var defaultRulesJSON []byte

// Jurisdiction holds the advertising rules for one country (ISO-3166 alpha-2)
// or sub-national jurisdiction (e.g. "CA-ON", "US-NJ").
type Jurisdiction struct {
	Name                string   `json:"name"`
	MinAge              int      `json:"min_age"`
	RequiredDisclaimers []string `json:"required_disclaimers"` // at least one must appear in the creative
	Regulator           string   `json:"regulator"`
	Notes               string   `json:"notes"`
}

type BannedPattern struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Pattern string `json:"pattern"` // regexp, matched against normalized (lowercase, no accents) text
	re      *regexp.Regexp
}

type RuleSet struct {
	Version       string                  `json:"version"`
	DefaultMinAge int                     `json:"default_min_age"`
	Jurisdictions map[string]Jurisdiction `json:"jurisdictions"`
	Banned        []BannedPattern         `json:"banned_patterns"`
}

func LoadRules(raw []byte) (*RuleSet, error) {
	var rs RuleSet
	if err := json.Unmarshal(raw, &rs); err != nil {
		return nil, err
	}
	for i := range rs.Banned {
		re, err := regexp.Compile(rs.Banned[i].Pattern)
		if err != nil {
			return nil, fmt.Errorf("banned pattern %s: %w", rs.Banned[i].Code, err)
		}
		rs.Banned[i].re = re
	}
	if rs.DefaultMinAge == 0 {
		rs.DefaultMinAge = 18
	}
	return &rs, nil
}

// ---- request / response ----

type License struct {
	Jurisdiction  string    `json:"jurisdiction"`
	Regulator     string    `json:"regulator"`
	LicenseNumber string    `json:"license_number"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type TenantInfo struct {
	Licenses []License `json:"licenses"`
	// platform -> jurisdictions where the advertiser account is certified /
	// authorized for gambling ads (Google gambling certification, Meta written permission).
	PlatformCertifications map[string][]string `json:"platform_certifications"`
}

type Creative struct {
	Headline    string   `json:"headline"`
	PrimaryText string   `json:"primary_text"`
	Voiceover   string   `json:"voiceover"`
	Scenes      []string `json:"scenes"`
	CTA         string   `json:"cta"`
	Disclaimer  string   `json:"disclaimer"`
}

type CheckRequest struct {
	// "operator" (casino B2C, por defecto) o "b2b" (proveedor de herramientas para casinos).
	Kind      string     `json:"kind"`
	Tenant    TenantInfo `json:"tenant"`
	Countries []string   `json:"countries"`
	Platforms []string   `json:"platforms"`
	Creative  *Creative  `json:"creative,omitempty"`
	AgeMin    int        `json:"age_min"`
}

type Violation struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "block" | "warn"
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}

type CheckResponse struct {
	Approved            bool                `json:"approved"`
	Violations          []Violation         `json:"violations"`
	RequiredAgeMin      int                 `json:"required_age_min"`
	RequiredDisclaimers map[string][]string `json:"required_disclaimers"`
	RulesVersion        string              `json:"rules_version"`
}

// ---- engine ----

var stripAccents = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

func normalize(s string) string {
	out, _, err := transform.String(stripAccents, strings.ToLower(s))
	if err != nil {
		return strings.ToLower(s)
	}
	return out
}

func (rs *RuleSet) jurisdiction(code string) (Jurisdiction, bool) {
	j, ok := rs.Jurisdictions[strings.ToUpper(code)]
	return j, ok
}

func (rs *RuleSet) Check(req CheckRequest, now time.Time) CheckResponse {
	resp := CheckResponse{
		RequiredDisclaimers: map[string][]string{},
		RulesVersion:        rs.Version,
		Violations:          []Violation{},
	}
	block := func(code, field, msg string) {
		resp.Violations = append(resp.Violations, Violation{Code: code, Severity: "block", Field: field, Message: msg})
	}
	warn := func(code, field, msg string) {
		resp.Violations = append(resp.Violations, Violation{Code: code, Severity: "warn", Field: field, Message: msg})
	}

	// B2B: el anuncio va dirigido a empresas (software/servicios para casinos), no es
	// publicidad de juego al público: no aplican licencias, certificaciones ni avisos de juego.
	if req.Kind == "b2b" {
		if len(req.Countries) == 0 {
			block("NO_COUNTRIES", "countries", "debe indicar al menos un país de destino")
		}
		if len(req.Platforms) == 0 {
			block("NO_PLATFORMS", "platforms", "debe indicar al menos una plataforma")
		}
		resp.Approved = len(resp.Violations) == 0
		resp.RequiredAgeMin = 18
		return resp
	}

	if len(req.Countries) == 0 {
		block("NO_COUNTRIES", "countries", "debe indicar al menos un país/jurisdicción de destino")
	}
	if len(req.Platforms) == 0 {
		block("NO_PLATFORMS", "platforms", "debe indicar al menos una plataforma")
	}

	// 1. Licencias y certificaciones por jurisdicción.
	minAge := rs.DefaultMinAge
	for _, c := range req.Countries {
		c = strings.ToUpper(c)
		j, known := rs.jurisdiction(c)
		if !known {
			block("UNKNOWN_JURISDICTION", "countries", fmt.Sprintf("%s no está en el catálogo de reglas; agréguelo y verifique su regulación antes de anunciar", c))
			continue
		}
		if j.MinAge > minAge {
			minAge = j.MinAge
		}
		resp.RequiredDisclaimers[c] = j.RequiredDisclaimers

		if !hasValidLicense(req.Tenant.Licenses, c, now) {
			block("NO_LICENSE", "tenant.licenses", fmt.Sprintf("el operador no tiene licencia vigente registrada para %s", c))
		} else if lic := expiringLicense(req.Tenant.Licenses, c, now, 30*24*time.Hour); lic != nil {
			warn("LICENSE_EXPIRING", "tenant.licenses", fmt.Sprintf("la licencia para %s vence el %s", c, lic.ExpiresAt.Format("2006-01-02")))
		}
		for _, p := range req.Platforms {
			if !contains(req.Tenant.PlatformCertifications[p], c) {
				block("PLATFORM_NOT_CERTIFIED", "tenant.platform_certifications",
					fmt.Sprintf("la cuenta de %s no está certificada/autorizada para anuncios de juego en %s", p, c))
			}
		}
	}
	resp.RequiredAgeMin = minAge
	if req.AgeMin < minAge {
		block("AGE_TOO_LOW", "age_min", fmt.Sprintf("la segmentación debe ser %d+ (recibido %d)", minAge, req.AgeMin))
	}

	// 2. Contenido del creativo.
	if req.Creative != nil {
		cr := req.Creative
		fields := map[string]string{
			"headline":     cr.Headline,
			"primary_text": cr.PrimaryText,
			"voiceover":    cr.Voiceover,
			"cta":          cr.CTA,
			"scenes":       strings.Join(cr.Scenes, " \n "),
		}
		for field, text := range fields {
			n := normalize(text)
			for _, b := range rs.Banned {
				if b.re.MatchString(n) {
					block(b.Code, field, b.Message)
				}
			}
		}
		allText := normalize(strings.Join([]string{cr.Disclaimer, cr.PrimaryText, cr.Voiceover, strings.Join(cr.Scenes, " ")}, " "))
		if !strings.Contains(allText, fmt.Sprintf("%d+", minAge)) && !strings.Contains(allText, fmt.Sprintf("+%d", minAge)) {
			block("MISSING_AGE_BADGE", "disclaimer", fmt.Sprintf("el creativo debe mostrar la edad mínima (%d+)", minAge))
		}
		for c, ds := range resp.RequiredDisclaimers {
			if len(ds) == 0 {
				continue
			}
			found := false
			for _, d := range ds {
				if strings.Contains(allText, normalize(d)) {
					found = true
					break
				}
			}
			if !found {
				block("MISSING_DISCLAIMER", "disclaimer", fmt.Sprintf("falta el aviso obligatorio para %s (uno de: %q)", c, ds))
			}
		}
	}

	resp.Approved = true
	for _, v := range resp.Violations {
		if v.Severity == "block" {
			resp.Approved = false
			break
		}
	}
	return resp
}

func hasValidLicense(ls []License, code string, now time.Time) bool {
	for _, l := range ls {
		if matchesJurisdiction(l.Jurisdiction, code) && (l.ExpiresAt.IsZero() || l.ExpiresAt.After(now)) {
			return true
		}
	}
	return false
}

func expiringLicense(ls []License, code string, now time.Time, window time.Duration) *License {
	for i, l := range ls {
		if matchesJurisdiction(l.Jurisdiction, code) && !l.ExpiresAt.IsZero() && l.ExpiresAt.After(now) && l.ExpiresAt.Before(now.Add(window)) {
			return &ls[i]
		}
	}
	return nil
}

// A license for "CA-ON" only covers "CA-ON"; a national license "MX" covers "MX".
func matchesJurisdiction(licensed, target string) bool {
	return strings.EqualFold(licensed, target)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}
