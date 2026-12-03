// orchestrator: API central de ZENTRIX. Recibe briefs de campaña y coordina
// creative-ai, compliance, video-renderer y los conectores de Meta y Google Ads.
package main

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}

func must(err error, msg string) {
	if err != nil {
		slog.Error(msg, "err", err)
		os.Exit(1)
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	apiKey := os.Getenv("ADMIN_API_KEY")
	if len(apiKey) < 16 {
		slog.Error("ADMIN_API_KEY debe tener al menos 16 caracteres")
		os.Exit(1)
	}
	sealer, err := NewSealer(os.Getenv("MASTER_KEY"))
	must(err, "MASTER_KEY")

	if m := os.Getenv("ADS_DEFAULT_MODE"); m == "sandbox" || m == "live" {
		DefaultAdsMode = m
	}
	store, err := OpenStore(ctx, env("DATABASE_URL", "postgres://zentrix:zentrix@localhost:5432/zentrix"))
	must(err, "postgres")
	must(store.Migrate(ctx), "migraciones")

	// Al reiniciar: lo que quedó a medio generar vuelve a la cola; lo que quedó a medio
	// publicar se marca para revisión manual (para no duplicar anuncios pagados).
	store.db.Exec(ctx, `UPDATE campaigns SET status='queued' WHERE status IN ('generating','rendering')`)
	store.db.Exec(ctx, `UPDATE campaigns SET status='failed', error='publicación interrumpida por reinicio: revisar en las plataformas antes de reintentar' WHERE status='publishing'`)

	svc := &Services{
		Compliance:    env("COMPLIANCE_URL", "http://localhost:8081"),
		CreativeAI:    env("CREATIVE_AI_URL", "http://localhost:8082"),
		VideoRenderer: env("VIDEO_RENDERER_URL", "http://localhost:8083"),
		Ads: map[string]string{
			"meta":   env("ADS_META_URL", "http://localhost:8084"),
			"google": env("ADS_GOOGLE_URL", "http://localhost:8085"),
		},
		Sandbox: map[string]string{
			"meta":   env("ADS_META_SANDBOX_URL", env("ADS_META_URL", "http://localhost:8084")),
			"google": env("ADS_GOOGLE_SANDBOX_URL", env("ADS_GOOGLE_URL", "http://localhost:8085")),
		},
		http: &http.Client{},
	}

	pipe := &Pipeline{
		store: store, svc: svc, sealer: sealer,
		maxRevision: envInt("MAX_REVISIONS", 2),
		formats:     strings.Split(env("VIDEO_FORMATS", "9x16,1x1,16x9"), ","),
		workers:     envInt("WORKERS", 4),
	}
	go pipe.Run(ctx)

	opt := &Optimizer{
		store: store, svc: svc, sealer: sealer,
		interval:       time.Duration(envInt("OPTIMIZE_INTERVAL_MIN", 60)) * time.Minute,
		minImpressions: int64(envInt("OPTIMIZE_MIN_IMPRESSIONS", 2000)),
		ratio:          0.5,
	}
	go opt.Run(ctx)

	ctl := &AdsControl{store: store, svc: svc, sealer: sealer}
	auto := &Autopilot{store: store, ctl: ctl, interval: time.Duration(envInt("AUTOPILOT_INTERVAL_MIN", 10)) * time.Minute}
	go auto.Run(ctx)

	strat := &Strategist{store: store, svc: svc, sealer: sealer, pipe: pipe, ctl: ctl, interval: time.Duration(envInt("STRATEGY_INTERVAL_MIN", 360)) * time.Minute}
	go strat.Run(ctx)

	oauthKey := sha256.Sum256([]byte("zentrix-oauth-state:" + os.Getenv("MASTER_KEY")))
	health := &HealthMonitor{store: store, svc: svc, sealer: sealer, interval: time.Duration(envInt("ACCOUNT_CHECK_MIN", 30)) * time.Minute}
	go health.Run(ctx)
	social := NewSocial(store, svc, sealer)
	go social.Run(ctx)

	lib := NewLibrary(store, svc, sealer)
	lib.Resume(ctx)
	api := &API{store: store, svc: svc, sealer: sealer, ctl: ctl, strategist: strat, library: lib, social: social, health: health, apiKey: apiKey, oauthKey: oauthKey[:], mediaDir: env("MEDIA_DIR", "/data")}
	srv := &http.Server{Addr: env("ADDR", ":8080"), Handler: api.Routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	slog.Info("orchestrator escuchando", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		must(err, "server")
	}
}
