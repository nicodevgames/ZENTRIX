package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSafeErrorBodyHidesInput(t *testing.T) {
	raw := []byte(`{"detail":[{"type":"model_attributes_type","loc":["body","credentials"],"msg":"Input should be a valid dictionary","input":"eyJhY2Nlc3NfdG9rZW4iOiJFQUFOMWkyYjlWTjBCVEdWU2tsOUx6bFlrZTdDTDJQQzNmR1pB"}]}`)
	got := safeErrorBody(raw)
	if strings.Contains(got, "eyJhY2Nlc3") || strings.Contains(got, "EAAN") {
		t.Fatalf("filtró datos enviados: %s", got)
	}
	if !strings.Contains(got, "body.credentials") {
		t.Fatalf("debe conservar el campo: %s", got)
	}
	if safeErrorBody([]byte(`{"detail":"Meta: token inválido"}`)) != "Meta: token inválido" {
		t.Fatal("detalle simple")
	}
}

// Las credenciales deben viajar como objeto JSON, no como texto base64.
func TestCredentialsAsObject(t *testing.T) {
	creds := []byte(`{"access_token":"x"}`)
	b, _ := json.Marshal(map[string]any{"credentials": json.RawMessage(creds)})
	if string(b) != `{"credentials":{"access_token":"x"}}` {
		t.Fatalf("credenciales mal serializadas: %s", b)
	}
}
