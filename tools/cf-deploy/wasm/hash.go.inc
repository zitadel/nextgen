// Built as cmd/benchmark-hash. Only reachable via a private Container port.
package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"time"

	"github.com/zitadel/nextgen/internal/crypto"
)

var slot = make(chan struct{}, 1)

func handle(w http.ResponseWriter, r *http.Request) {
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	default:
		w.WriteHeader(503)
		return
	}
	var input struct {
		Config              crypto.HashConfig
		Project             *crypto.HasherConfig
		Op, Encoded, Target string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&input); err != nil {
		w.WriteHeader(400)
		return
	}
	f, err := input.Config.NewHasherFactory()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	h := f.Default()
	if input.Project != nil {
		h, err = f.New(*input.Project)
		if err != nil {
			w.WriteHeader(500)
			return
		}
	}
	var value string
	switch input.Op {
	case "hash":
		value, err = h.Hash(r.Context(), input.Target)
	case "verify":
		err = h.VerifyHash(r.Context(), input.Encoded, input.Target)
	case "upgrade":
		value, err = h.VerifyAndRehash(r.Context(), input.Encoded, input.Target)
	default:
		w.WriteHeader(400)
		return
	}
	state := "ok"
	switch {
	case err == nil:
	case errors.Is(err, crypto.ErrRehashFailed):
		state = "rehash"
	case errors.Is(err, crypto.ErrHashMismatch):
		state = "mismatch"
	case errors.Is(err, crypto.ErrPasswordTooLong):
		state = "long"
	case errors.Is(err, crypto.ErrHashingBusy):
		state = "busy"
	default:
		state = "invalid"
	}
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"state": state, "value": value})
}

func main() {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hash", handle)
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	s := http.Server{Addr: ":8080", Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	if s.ListenAndServe() != nil {
		panic("hash server stopped")
	}
}
