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
