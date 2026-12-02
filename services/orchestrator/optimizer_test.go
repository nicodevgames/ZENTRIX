package main

import (
	"encoding/base64"
	"sort"
	"testing"
)

func TestPickLosersCTR(t *testing.T) {
	m := map[string]AdMetrics{
		"a": {Impressions: 10000, Clicks: 300}, // 3%
		"b": {Impressions: 10000, Clicks: 100}, // 1% -> perdedora
		"c": {Impressions: 500, Clicks: 0},     // poco volumen -> se respeta
	}
	active := map[string]bool{"a": true, "b": true, "c": true}
	got := PickLosers(m, active, 2000, 0.5)
	if len(got) != 1 || got[0] != "b" {
		t.Fatalf("esperaba [b], obtuve %v", got)
	}
}

func TestPickLosersPrefersConversions(t *testing.T) {
	m := map[string]AdMetrics{
		"a": {Impressions: 10000, Clicks: 500, Conversions: 2},  // mucho CTR, pocas conversiones
		"b": {Impressions: 10000, Clicks: 100, Conversions: 20}, // gana por conversiones
	}
	got := PickLosers(m, map[string]bool{"a": true, "b": true}, 2000, 0.5)
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("esperaba [a], obtuve %v", got)
	}
}

func TestPickLosersNeverPausesAll(t *testing.T) {
	m := map[string]AdMetrics{"a": {Impressions: 5000, Clicks: 0}, "b": {Impressions: 5000, Clicks: 0}}
	if got := PickLosers(m, map[string]bool{"a": true, "b": true}, 2000, 0.5); got != nil {
		t.Fatalf("no debe pausar nada, obtuve %v", got)
	}
	m2 := map[string]AdMetrics{"a": {Impressions: 5000, Clicks: 100}, "b": {Impressions: 5000, Clicks: 10}, "c": {Impressions: 5000, Clicks: 5}}
	got := PickLosers(m2, map[string]bool{"a": true, "b": true, "c": true}, 2000, 0.5)
	sort.Strings(got)
	if len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("esperaba [b c], obtuve %v", got)
	}
}

func TestSealerRoundTrip(t *testing.T) {
	s, err := NewSealer(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := s.Seal([]byte(`{"access_token":"x"}`))
	plain, err := s.Open(sealed)
	if err != nil || string(plain) != `{"access_token":"x"}` {
		t.Fatalf("round trip falló: %v %s", err, plain)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := s.Open(sealed); err == nil {
		t.Fatal("debe detectar manipulación")
	}
}

func TestClassifyAngles(t *testing.T) {
	st := []AngleStat{
		{Angle: "mesas en vivo", Impressions: 10000, Clicks: 300},
		{Angle: "bono", Impressions: 10000, Clicks: 280},
		{Angle: "pagos rápidos", Impressions: 10000, Clicks: 100},
		{Angle: "nuevo", Impressions: 300, Clicks: 1},
	}
	ClassifyAngles(st, 1000)
	want := []string{"winner", "winner", "loser", "testing"}
	for i, w := range want {
		if st[i].Verdict != w {
			t.Errorf("%s: esperaba %s, obtuve %s", st[i].Angle, w, st[i].Verdict)
		}
	}
	// Con conversiones manda la tasa de conversión, no el CTR.
	st2 := []AngleStat{{Angle: "a", Impressions: 5000, Clicks: 400, Conversions: 1}, {Angle: "b", Impressions: 5000, Clicks: 100, Conversions: 10}}
	ClassifyAngles(st2, 1000)
	if st2[0].Verdict != "loser" || st2[1].Verdict != "winner" {
		t.Errorf("conversiones: %+v", st2)
	}
}

func TestPickAccount(t *testing.T) {
	accts := []AdAccount{
		{ID: "a", Platform: "meta", Health: "active"},
		{ID: "b", Platform: "meta", IsDefault: true, Health: "disabled", HealthDetail: "políticas"},
		{ID: "c", Platform: "google", Health: "unknown"},
	}
	// La principal está deshabilitada: NO salta sola a otra cuenta.
	if _, err := pickAccount(accts, "meta", nil); err == nil {
		t.Fatal("no debe publicar en una cuenta deshabilitada ni saltar sola a otra")
	}
	// El usuario eligió explícitamente otra cuenta sana del cliente.
	if a, err := pickAccount(accts, "meta", map[string]string{"meta": "a"}); err != nil || a.ID != "a" {
		t.Fatalf("debe respetar la cuenta elegida: %v %v", a, err)
	}
	if a, err := pickAccount(accts, "google", nil); err != nil || a.ID != "c" {
		t.Fatalf("google: %v %v", a, err)
	}
	if _, err := pickAccount(accts, "tiktok", nil); err == nil {
		t.Fatal("sin cuenta debe fallar")
	}
	// Publicaciones antiguas sin cuenta registrada: se usa la principal.
	if got := accountForPub(accts, Publication{Platform: "meta"}); got == nil || got.ID != "b" {
		t.Fatalf("accountForPub: %v", got)
	}
	id := "a"
	if got := accountForPub(accts, Publication{Platform: "meta", AdAccountID: &id}); got == nil || got.ID != "a" {
		t.Fatalf("accountForPub con id: %v", got)
	}
}
