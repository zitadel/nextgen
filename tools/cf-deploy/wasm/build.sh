#!/usr/bin/env bash
set -euo pipefail
lab="$(cd "$(dirname "$0")" && pwd)"
tools="$(dirname "$lab")"
out="$tools/dist/wasm"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$out/image"
cp "$lab"/{cloudflare.config.ts,worker.mjs,restore.mjs,runtime.mjs} "$tools"/{package.json,vite.config.ts} "$out/"
cp "$tools/dist/api/release.json" "$out/release.json"
cp "$lab/Dockerfile" "$out/image/"
ln -sfn ../../node_modules "$out/node_modules"
cd "$SOURCE/apps/api"
python3 "$lab/overlay.py" "$work"
export CGO_ENABLED=0
flags=(-trimpath -buildvcs=false -ldflags="-s -w")
# A virtual package has no directory for go test's chdir or go vet.
go test -vet=off -c -overlay="$work/native.json" -o "$work/policy.test" ./cmd/benchmark-hash
"$work/policy.test" -test.v
GOOS=linux GOARCH=amd64 go build "${flags[@]}" -overlay="$work/native.json" -o "$out/image/hasher" ./cmd/benchmark-hash
GOOS=js GOARCH=wasm go build "${flags[@]}" -overlay="$work/overlay.json" -tags noconsole -o "$work/full.wasm" ./cmd/cloud-launcher
cp -f "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
cp "${CA_BUNDLE:-/etc/ssl/certs/ca-certificates.crt}" "$out/roots.bin"
if [[ -z "${WASMOPT:-}" ]]; then
  arch=binaryen-version_134.a-x86_64-linux.tar.gz
  curl --fail --location --retry 3 -o "$work/bin.tgz" "https://github.com/WebAssembly/binaryen/releases/download/version_134.a/$arch"
  echo "1d36402f83ccef82f7d53ed5cc4a1f55b73b4e9e141e469397cdcdc33d46f6dd  $work/bin.tgz" | sha256sum --check
  tar -C "$work" -xzf "$work/bin.tgz"
  WASMOPT="$work/binaryen-version_134.a/bin/wasm-opt"
fi
"$WASMOPT" --enable-bulk-memory --enable-nontrapping-float-to-int --enable-sign-ext --enable-mutable-globals -Oz "$work/full.wasm" -o "$work/opt.wasm"
python3 "$lab/pack.py" "$work/opt.wasm" "$out"
node "$lab/check.mjs" "$work/opt.wasm" "$out"
cd "$out"
cf build
cf deploy --prebuilt --dry-run
