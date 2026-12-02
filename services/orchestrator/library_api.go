package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	maxLibraryUpload = 4 << 30 // 4 GB por video
	minFreeDisk      = 3 << 30 // no llenar el disco del servidor
)

var libraryExt = map[string]bool{".mp4": true, ".mov": true, ".m4v": true, ".webm": true, ".mkv": true}

func uuid4() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func freeBytes(dir string) uint64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 1 << 62
	}
	return st.Bavail * uint64(st.Bsize)
}

func (a *API) listLibrary(w http.ResponseWriter, r *http.Request) {
	assets, err := a.store.Library(r.Context(), r.PathValue("id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	if assets == nil {
		assets = []*LibraryAsset{}
	}
	writeJSON(w, 200, map[string]any{"assets": assets, "free_bytes": freeBytes(a.mediaDir)})
}

// uploadLibrary recibe el video en streaming (sin cargarlo en memoria) y lanza el análisis.
func (a *API) uploadLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tenantID := r.PathValue("id")
	if _, err := a.store.GetTenant(ctx, tenantID); err != nil {
		storeErr(w, err)
		return
	}
	if r.ContentLength > 0 && freeBytes(a.mediaDir) < uint64(r.ContentLength)+minFreeDisk {
		writeErr(w, 507, errors.New("no hay espacio suficiente en el servidor para este video; libera espacio o amplía el disco"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLibraryUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, fmt.Errorf("subida inválida: %w", err))
		return
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			writeErr(w, 400, errors.New("falta el archivo"))
			return
		}
		if err != nil {
			writeErr(w, 400, fmt.Errorf("subida inválida: %w", err))
			return
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		name := filepath.Base(part.FileName())
		ext := strings.ToLower(filepath.Ext(name))
		if !libraryExt[ext] {
			writeErr(w, 400, errors.New("formato no permitido: sube MP4, MOV, M4V, WEBM o MKV"))
			return
		}
		id := uuid4()
		dir := filepath.Join(a.mediaDir, "library", tenantID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			storeErr(w, err)
			return
		}
		dst := filepath.Join(dir, id+ext)
		f, err := os.Create(dst)
		if err != nil {
			storeErr(w, err)
			return
		}
		n, err := io.Copy(f, part)
		f.Close()
		if err != nil {
			os.Remove(dst)
			writeErr(w, 400, fmt.Errorf("la subida se interrumpió: %w", err))
			return
		}
		asset := &LibraryAsset{ID: id, TenantID: tenantID, Filename: name, Path: dst, SizeBytes: n}
		if err := a.store.CreateAsset(ctx, asset); err != nil {
			os.Remove(dst)
			storeErr(w, err)
			return
		}
		go a.library.Process(context.Background(), asset)
		asset.Clips = []LibraryClip{}
		writeJSON(w, 201, asset)
		return
	}
}

func (a *API) deleteLibraryAsset(w http.ResponseWriter, r *http.Request) {
	asset, err := a.store.DeleteAsset(r.Context(), r.PathValue("id"), r.PathValue("aid"))
	if err != nil {
		storeErr(w, err)
		return
	}
	os.Remove(asset.Path)
	os.RemoveAll(filepath.Join(a.mediaDir, "library", asset.TenantID, asset.ID))
	w.WriteHeader(204)
}

func (a *API) patchClip(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := a.store.SetClipEnabled(r.Context(), r.PathValue("id"), r.PathValue("cid"), in.Enabled); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"enabled": in.Enabled})
}

// excludeCreative: en la previsualización, el usuario descarta o recupera una variante.
func (a *API) excludeCreative(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Excluded bool `json:"excluded"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	c, err := a.store.GetCampaign(ctx, r.PathValue("id"))
	if err != nil {
		storeErr(w, err)
		return
	}
	if c.Status != "review" {
		writeErr(w, 409, errors.New("solo se pueden excluir variantes mientras la campaña espera revisión"))
		return
	}
	if err := a.store.SetCreativeExcluded(ctx, c.ID, r.PathValue("crid"), in.Excluded); err != nil {
		storeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"excluded": in.Excluded})
}
