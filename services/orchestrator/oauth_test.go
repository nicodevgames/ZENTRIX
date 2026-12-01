package main

import (
	"strings"
	"testing"
	"time"
)

func TestOAuthState(t *testing.T) {
	a := &API{oauthKey: []byte("clave-de-prueba")}
	s := a.signState(oauthState{Tenant: "t1", Platform: "meta", Nonce: "n", Exp: time.Now().Add(time.Minute).Unix()})
	got, err := a.verifyState(s)
	if err != nil || got.Tenant != "t1" || got.Platform != "meta" {
		t.Fatalf("state válido rechazado: %v %+v", err, got)
	}
	// Manipular el tenant debe invalidar la firma.
	payload, sig, _ := strings.Cut(s, ".")
	if _, err := a.verifyState(payload + "x." + sig); err == nil {
		t.Fatal("aceptó un state manipulado")
	}
	if _, err := (&API{oauthKey: []byte("otra")}).verifyState(s); err == nil {
		t.Fatal("aceptó un state firmado con otra clave")
	}
	old := a.signState(oauthState{Tenant: "t1", Platform: "meta", Exp: time.Now().Add(-time.Minute).Unix()})
	if _, err := a.verifyState(old); err == nil {
		t.Fatal("aceptó un state expirado")
	}
}

func TestIsIPHost(t *testing.T) {
	for in, want := range map[string]bool{"http://162.243.162.154:8080": true, "http://localhost:8080": true, "https://zentrix.ejemplo.com": false} {
		if isIPHost(in) != want {
			t.Errorf("isIPHost(%s) != %v", in, want)
		}
	}
}
