package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"
)

// Library procesa los videos que sube el cliente: los corta en clips (video-renderer)
// y la IA describe y etiqueta cada clip (creative-ai) para poder usarlos en los anuncios.
type Library struct {
	store  *Store
	svc    *Services
	sealer *Sealer
	sem    chan struct{} // limita cuántos videos se procesan a la vez (CPU del servidor)
}

func NewLibrary(store *Store, svc *Services, sealer *Sealer) *Library {
	return &Library{store: store, svc: svc, sealer: sealer, sem: make(chan struct{}, 1)}
}

// Resume retoma los videos que quedaron a medias tras un reinicio.
func (l *Library) Resume(ctx context.Context) {
	assets, err := l.store.AssetsByStatus(ctx, "processing")
	if err != nil {
		return
	}
	for _, a := range assets {
		go l.Process(context.WithoutCancel(ctx), a)
	}
}

func (l *Library) Process(ctx context.Context, a *LibraryAsset) {
	l.sem <- struct{}{}
	defer func() { <-l.sem }()
	defer func() {
		if r := recover(); r != nil {
			l.store.FailAsset(ctx, a.ID, fmt.Sprint("error interno: ", r))
		}
	}()
	if err := l.process(ctx, a); err != nil {
		slog.Error("biblioteca: análisis falló", "asset", a.ID, "err", err)
		l.store.FailAsset(ctx, a.ID, err.Error())
	}
}

func (l *Library) process(ctx context.Context, a *LibraryAsset) error {
	var seg SegmentResponse
	if err := l.svc.post(ctx, l.svc.VideoRenderer+"/v1/library/segment", 45*time.Minute,
		SegmentRequest{AssetID: a.ID, TenantID: a.TenantID, Path: a.Path}, &seg); err != nil {
		return fmt.Errorf("no se pudo leer el video: %w", err)
	}
	if len(seg.Clips) == 0 {
		return fmt.Errorf("no se encontraron escenas utilizables en el video")
	}
	a.DurationS, a.Width, a.Height, a.Thumbnail = seg.DurationS, seg.Width, seg.Height, seg.Thumbnail

	clips := make([]LibraryClip, len(seg.Clips))
	req := DescribeRequest{Filename: a.Filename, AnthropicAPIKey: settingValue(ctx, l.store, l.sealer, SettingAnthropicKey)}
	for i, c := range seg.Clips {
		clips[i] = LibraryClip{Idx: i, StartS: c.StartS, DurationS: c.DurationS, Thumbnail: c.Thumbnail}
		req.Clips = append(req.Clips, DescribeClipReq{ID: strconv.Itoa(i), Thumbnail: c.Thumbnail})
	}
	// Si la IA falla (p. ej. sin clave), los clips se guardan igual, sin descripción.
	var desc DescribeResponse
	if err := l.svc.post(ctx, l.svc.CreativeAI+"/v1/clips/describe", 20*time.Minute, req, &desc); err != nil {
		slog.Warn("biblioteca: no se pudieron describir los clips", "asset", a.ID, "err", err)
	} else {
		a.Summary = desc.Summary
		for _, d := range desc.Clips {
			if i, err := strconv.Atoi(d.ID); err == nil && i >= 0 && i < len(clips) {
				clips[i].Description, clips[i].Tags = d.Description, d.Tags
			}
		}
	}
	return l.store.FinishAsset(ctx, a, clips)
}

// settingValue devuelve un ajuste descifrado, o "" si no existe.
func settingValue(ctx context.Context, st *Store, sealer *Sealer, key string) string {
	enc, _, err := st.GetSetting(ctx, key)
	if err != nil {
		return ""
	}
	plain, err := sealer.Open(enc)
	if err != nil {
		return ""
	}
	return string(plain)
}
