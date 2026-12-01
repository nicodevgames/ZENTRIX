package main

import (
	"testing"
	"time"
)

func mustRules(t *testing.T) *RuleSet {
	t.Helper()
	rs, err := LoadRules(defaultRulesJSON)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

var now = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

func okTenant() TenantInfo {
	return TenantInfo{
		Licenses: []License{{Jurisdiction: "MX", ExpiresAt: now.AddDate(1, 0, 0)}},
		PlatformCertifications: map[string][]string{"meta": {"MX"}, "google": {"MX"}},
	}
}

func okCreative() *Creative {
	return &Creative{
		Headline:    "Vive la emoción del casino en vivo",
		PrimaryText: "Mesas en vivo 24/7 con crupieres reales.",
		Voiceover:   "Descubre nuestras mesas en vivo.",
		CTA:         "Regístrate",
		Disclaimer:  "+18. Juega con responsabilidad.",
	}
}

func codes(r CheckResponse) map[string]bool {
	m := map[string]bool{}
	for _, v := range r.Violations {
		m[v.Code] = true
	}
	return m
}

func TestApproved(t *testing.T) {
	r := mustRules(t).Check(CheckRequest{Tenant: okTenant(), Countries: []string{"MX"}, Platforms: []string{"meta", "google"}, Creative: okCreative(), AgeMin: 18}, now)
	if !r.Approved {
		t.Fatalf("esperaba aprobado, violaciones: %+v", r.Violations)
	}
}

func TestBlocks(t *testing.T) {
	rs := mustRules(t)
	cases := map[string]func(*CheckRequest){
		"NO_LICENSE":             func(r *CheckRequest) { r.Tenant.Licenses = nil },
		"PLATFORM_NOT_CERTIFIED": func(r *CheckRequest) { r.Tenant.PlatformCertifications["google"] = nil },
		"AGE_TOO_LOW":            func(r *CheckRequest) { r.AgeMin = 16 },
		"GUARANTEED_WIN":         func(r *CheckRequest) { r.Creative.Headline = "Ganancias GARANTIZADAS cada día" },
		"RISK_FREE":              func(r *CheckRequest) { r.Creative.PrimaryText = "Apuesta sin riesgo" },
		"EASY_MONEY":             func(r *CheckRequest) { r.Creative.Voiceover = "La forma de ganar dinero fácil" },
		"MINORS_APPEAL":          func(r *CheckRequest) { r.Creative.Scenes = []string{"niños jugando"} },
		"MISSING_DISCLAIMER":     func(r *CheckRequest) { r.Creative.Disclaimer = "+18" },
		"MISSING_AGE_BADGE":      func(r *CheckRequest) { r.Creative.Disclaimer = "Juega con responsabilidad" },
		"UNKNOWN_JURISDICTION":   func(r *CheckRequest) { r.Countries = []string{"ZZ"} },
	}
	for code, mutate := range cases {
		t.Run(code, func(t *testing.T) {
			req := CheckRequest{Tenant: okTenant(), Countries: []string{"MX"}, Platforms: []string{"meta", "google"}, Creative: okCreative(), AgeMin: 18}
			mutate(&req)
			r := rs.Check(req, now)
			if r.Approved || !codes(r)[code] {
				t.Fatalf("esperaba bloqueo %s, obtuve approved=%v %+v", code, r.Approved, r.Violations)
			}
		})
	}
}

func TestStricterAgeWins(t *testing.T) {
	rs := mustRules(t)
	tenant := okTenant()
	tenant.Licenses = append(tenant.Licenses, License{Jurisdiction: "US-NJ"})
	tenant.PlatformCertifications["meta"] = []string{"MX", "US-NJ"}
	cr := okCreative()
	cr.Disclaimer = "21+. Juega con responsabilidad. Gamble responsibly. 1-800-GAMBLER"
	r := rs.Check(CheckRequest{Tenant: tenant, Countries: []string{"MX", "US-NJ"}, Platforms: []string{"meta"}, Creative: cr, AgeMin: 18}, now)
	if r.RequiredAgeMin != 21 || !codes(r)["AGE_TOO_LOW"] {
		t.Fatalf("esperaba edad 21 obligatoria: %+v", r)
	}
}

func TestExpiredLicense(t *testing.T) {
	tenant := okTenant()
	tenant.Licenses[0].ExpiresAt = now.AddDate(0, 0, -1)
	r := mustRules(t).Check(CheckRequest{Tenant: tenant, Countries: []string{"MX"}, Platforms: []string{"meta"}, Creative: okCreative(), AgeMin: 18}, now)
	if !codes(r)["NO_LICENSE"] {
		t.Fatal("una licencia vencida no debe contar")
	}
}

func TestB2BSkipsGamblingRules(t *testing.T) {
	cr := &Creative{Headline: "El software que tu casino necesita", Disclaimer: ""}
	r := mustRules(t).Check(CheckRequest{Kind: "b2b", Countries: []string{"MX", "ZZ"}, Platforms: []string{"meta"}, Creative: cr, AgeMin: 18}, now)
	if !r.Approved {
		t.Fatalf("B2B no requiere licencia ni avisos: %+v", r.Violations)
	}
}
