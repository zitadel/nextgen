#!/usr/bin/env bash
# Mints what every preview server starts with and stores it in Secret
# Manager: a master key (preview-master-key, preview-master-key-id) and the
# root admin's bootstrap document (preview-admin-user, a password hash).
# OpenTofu never sees the values.
#
#   ADMIN_PASSWORD=... deploy/cloud/base/set-preview-app-secrets.sh [--email ADDR] [--admin-only]
#
# --admin-only replaces the root admin and keeps the master key, so
# existing preview databases stay readable.
#
# ADMIN_PASSWORD is the shared preview login's password; without it the
# script makes one and prints where it wrote it. A preview database imports
# the admin only while the user does not exist, so a new document reaches
# new preview databases only. A new master key makes existing preview
# databases unreadable: drop them (launcher drop-preview) after a rotation.
#
# Needs gcloud signed in as someone who may add secret versions in
# zitadel-cloud-preview, and the workspace's node dependencies
# (corepack pnpm install). Nothing here prints a secret.
set -euo pipefail
umask 077

project=zitadel-cloud-preview
email=admin@zitadel.com
admin_only=
while [ $# -gt 0 ]; do
  case $1 in
    --email) email="$2"; shift 2 ;;
    --admin-only) admin_only=1; shift ;;
    *) echo "usage: $0 [--email ADDR] [--admin-only]" >&2; exit 64 ;;
  esac
done

repo="$(cd "$(dirname "$0")/../../.." && pwd)"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

add() { # secret file
  gcloud secrets versions add "$1" --project="$project" --data-file="$2" >/dev/null
}

# AES-256 key wrap, as apps/cloud/setup-secrets.sh mints for Vercel.
node -e 'process.stdout.write(JSON.stringify({kty: "oct", alg: "A256KW", use: "enc",
  k: require("node:crypto").randomBytes(32).toString("base64url")}))' |
  base64 | tr -d '\n' >"$out/master-key.b64"
printf 'cloud-gcp-preview-%s' "$(date -u +%Y-%m-%d)" >"$out/master-key.id"

node "$repo/apps/cloud/admin-document.mjs" --email "$email" --out "$out" >/dev/null
base64 <"$out/admin-user.json" | tr -d '\n' >"$out/admin-user.b64"

if [ -z "$admin_only" ]; then
  add preview-master-key "$out/master-key.b64"
  add preview-master-key-id "$out/master-key.id"
fi
add preview-admin-user "$out/admin-user.b64"

if [ -z "${ADMIN_PASSWORD:-}" ]; then
  keep="$HOME/.zitadel/cloud/gcp-preview"
  mkdir -p "$keep"
  cp "$out/admin.json" "$keep/admin.json"
  echo "root admin $email: the password is in $keep/admin.json"
fi
if [ -n "$admin_only" ]; then
  echo "root admin $email stored; the master key is unchanged"
else
  echo "master key $(cat "$out/master-key.id") and root admin $email stored"
fi
