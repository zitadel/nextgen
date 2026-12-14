#!/usr/bin/env bash
# Builds the Go Wasm half and copies the Go glue and CA roots next to worker.mjs.
set -euo pipefail
cd "$(dirname "$0")"
(cd go && GOWORK=off GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o ../probe.wasm .)
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
# Mozilla roots for pgx's own TLS arm (PR 4022's direct path).
if [[ -f /etc/ssl/cert.pem ]]; then cp /etc/ssl/cert.pem roots.pem; else cp /etc/ssl/certs/ca-certificates.crt roots.pem; fi
