#!/usr/bin/env bash
# Fills an environment's secrets (preview.tf, staging.tf, production.tf) in
# Secret Manager.
# OpenTofu never sees the values, so the state holds none of them.
#
#   ADMIN_PASSWORD=... deploy/cloud/base/set-secrets.sh preview|staging|production [--email ADDR] [--only db|app|admin]
#
#   db     the `migrator` login on the environment's instance, with a new
#          password, and its URL (preview-db-migrator-url, staging-db-url,
#          production-db-url and production-db-migrator-url)
#   app    a new master key (<env>-master-key, <env>-master-key-id) and the
#          root admin
#   admin  the root admin's bootstrap document only (<env>-admin-user, a
#          password hash)
#
# Without --only it does all three: run it so once after the first apply.
# After that rotate one part at a time. A new master key makes the existing
# databases unreadable: staging and production keep their data, and preview
# databases have to be dropped (launcher drop-preview). A server imports the root admin
# only while that user does not exist, so a new document reaches new
# databases only. Previews pick a new database URL up on their next deploy;
# production pins every secret's version (deploy/cloud/production/env.sh),
# so a rotation there also needs that file changed, and a new database
# password breaks the running services until that change deploys. Give production a root
# admin password of its own: leave ADMIN_PASSWORD unset.
#
# ADMIN_PASSWORD is the root admin's password; without it the script makes
# one and prints where it wrote it.
#
# Needs gcloud signed in as someone who may change Cloud SQL users and add
# secret versions in the environment's project, and for app and admin the
# workspace's node dependencies (corepack pnpm install). Nothing here prints
# a secret.
set -euo pipefail
umask 077

usage() {
  echo "usage: $0 preview|staging|production [--email ADDR] [--only db|app|admin]" >&2
  exit 64
}

# The database the migrator's URL names, and the secrets that hold the URL.
# A preview's migrator creates a database per pull request, so its URL names
# the instance's own.
case "${1:-}" in
  preview) database=postgres db_secrets=(preview-db-migrator-url) ;;
  staging) database=zitadel db_secrets=(staging-db-url) ;;
  production) database=zitadel db_secrets=(production-db-url production-db-migrator-url) ;;
  *) usage ;;
esac
environment="$1"
shift
project="zitadel-cloud-${environment}"
instance="$environment"

email=admin@zitadel.com
only=
while [ $# -gt 0 ]; do
  case $1 in
    --email) email="${2:-}"; shift 2 || usage ;;
    --only) only="${2:-}"; shift 2 || usage ;;
    *) usage ;;
  esac
done
case "$only" in "" | db | app | admin) ;; *) usage ;; esac

repo="$(cd "$(dirname "$0")/../../.." && pwd)"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

add() { # secret file
  gcloud secrets versions add "$1" --project="$project" --data-file="$2" >/dev/null
}

if [ -z "$only" ] || [ "$only" = db ]; then
  connection="${project}:europe-west3:${instance}"
  api="https://sqladmin.googleapis.com/v1/projects/${project}/instances/${instance}/users"
  password="$(openssl rand -base64 48 | tr -dc 'A-Za-z0-9' | head -c 40)"
  token="$(gcloud auth print-access-token)"
  # The password goes in a request body, never on a command line.
  call() {
    printf '{"name":"migrator","password":"%s"}' "$password" | curl -fsS -X "$1" \
      -H "Authorization: Bearer ${token}" \
      -H "Content-Type: application/json" \
      --data-binary @- "$2" >/dev/null
  }
  if curl -fsS -H "Authorization: Bearer ${token}" "${api}/migrator" >/dev/null 2>&1; then
    call PUT "${api}?name=migrator"
  else
    call POST "${api}"
  fi
  # Cloud Run mounts the instance's socket under /cloudsql; with managed
  # pooling on, that path lands on the pooler (session mode).
  printf 'postgres://migrator:%s@/%s?host=/cloudsql/%s' "$password" "$database" "$connection" >"$out/db-url"
  for secret in "${db_secrets[@]}"; do
    add "$secret" "$out/db-url"
  done
  echo "migrator login set and its URL stored in ${db_secrets[*]}"
fi

if [ -z "$only" ] || [ "$only" = app ]; then
  # AES-256 key wrap, as apps/cloud/setup-secrets.sh mints for Vercel.
  node -e 'process.stdout.write(JSON.stringify({kty: "oct", alg: "A256KW", use: "enc",
    k: require("node:crypto").randomBytes(32).toString("base64url")}))' |
    base64 | tr -d '\n' >"$out/master-key.b64"
  printf 'cloud-gcp-%s-%s' "$environment" "$(date -u +%Y-%m-%d)" >"$out/master-key.id"
  add "${environment}-master-key" "$out/master-key.b64"
  add "${environment}-master-key-id" "$out/master-key.id"
  echo "master key $(cat "$out/master-key.id") stored"
fi

if [ "$only" != db ]; then
  node "$repo/apps/cloud/admin-document.mjs" --email "$email" --out "$out" >/dev/null
  base64 <"$out/admin-user.json" | tr -d '\n' >"$out/admin-user.b64"
  add "${environment}-admin-user" "$out/admin-user.b64"
  if [ -z "${ADMIN_PASSWORD:-}" ]; then
    keep="$HOME/.zitadel/cloud/gcp-${environment}"
    mkdir -p "$keep"
    cp "$out/admin.json" "$keep/admin.json"
    echo "root admin $email stored: the password is in $keep/admin.json"
  else
    echo "root admin $email stored"
  fi
fi
