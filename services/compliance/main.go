// compliance: valida licencias, certificaciones de plataforma, edad de
// segmentación y contenido de los creativos antes de publicar cualquier anuncio.
package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	raw := defaultRulesJSON
	if f := os.Getenv("RULES_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			slog.Error("leyendo RULES_FILE", "err", err)
			os.Exit(1)
		}
		raw = b
	}
	rules, err := LoadRules(raw)
	if err != nil {
		slog.Error("reglas inválidas", "err", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /v1/rules", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, rules) })
	mux.HandleFunc("POST /v1/check", func(w http.ResponseWriter, r *http.Request) {
		var req CheckRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, rules.Check(req, time.Now()))
	})

	addr := envOr("ADDR", ":8081")
	slog.Info("compliance escuchando", "addr", addr, "rules_version", rules.Version)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
