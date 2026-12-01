package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

// El servicio arranca 3 s después de la primera llamada: post debe esperar y no fallar.
func TestPostRetriesWhileServiceStarts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	go func() {
		time.Sleep(3 * time.Second)
		l, _ := net.Listen("tcp", addr)
		http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"ok":true}`)) }))
	}()
	s := &Services{http: &http.Client{}}
	var out map[string]bool
	if err := s.post(context.Background(), "http://"+addr+"/x", 30*time.Second, map[string]int{}, &out); err != nil || !out["ok"] {
		t.Fatalf("esperaba éxito tras reintentos: %v %v", err, out)
	}
}
