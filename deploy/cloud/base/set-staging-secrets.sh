#!/usr/bin/env bash
# Fills staging's secrets (staging.tf) in Secret Manager. OpenTofu never sees
# the values, so the state holds none of them.
#
#   ADMIN_PASSWORD=... deploy/cloud/base/set-staging-secrets.sh [--email ADDR] [--only db|app|admin]
#
#   db     the `migrator` login on the staging instance, with a new password,
#          and its URL (staging-db-url)
#   app    a new master key (staging-master-key, staging-master-key-id) and
#          the root admin
#   admin  the root admin's bootstrap document only (staging-admin-user)
#
# Without --only it does all three: run it so once after the first apply.
# Staging keeps its data, so after the first run rotate one part at a time:
# a new master key makes the existing database unreadable, and the server
# imports the root admin only while that user does not exist.
#
# Needs gcloud signed in as someone who may change Cloud SQL users and add
# secret versions in zitadel-cloud-staging, and the workspace's node
# dependencies (corepack pnpm install). Nothing here prints a secret.
set -euo pipefail
umask 077

project=zitadel-cloud-staging
instance=staging
database=zitadel
email=admin@zitadel.com
only=
while [ $# -gt 0 ]; do
  case $1 in
    --email) email="$2"; shift 2 ;;
    --only) only="$2"; shift 2 ;;
    *) echo "usage: $0 [--email ADDR] [--only db|app|admin]" >&2; exit 64 ;;
  esac
done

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
  add staging-db-url "$out/db-url"
  echo "migrator login set and its URL stored in staging-db-url"
fi

if [ -z "$only" ] || [ "$only" = app ]; then
  # AES-256 key wrap, as apps/cloud/setup-secrets.sh mints for Vercel.
  node -e 'process.stdout.write(JSON.stringify({kty: "oct", alg: "A256KW", use: "enc",
    k: require("node:crypto").randomBytes(32).toString("base64url")}))' |
    base64 | tr -d '\n' >"$out/master-key.b64"
  printf 'cloud-gcp-staging-%s' "$(date -u +%Y-%m-%d)" >"$out/master-key.id"
  add staging-master-key "$out/master-key.b64"
  add staging-master-key-id "$out/master-key.id"
  echo "master key $(cat "$out/master-key.id") stored"
fi

if [ -z "$only" ] || [ "$only" = app ] || [ "$only" = admin ]; then
  node "$repo/apps/cloud/admin-document.mjs" --email "$email" --out "$out" >/dev/null
  base64 <"$out/admin-user.json" | tr -d '\n' >"$out/admin-user.b64"
  add staging-admin-user "$out/admin-user.b64"
  if [ -z "${ADMIN_PASSWORD:-}" ]; then
    keep="$HOME/.zitadel/cloud/gcp-staging"
    mkdir -p "$keep"
    cp "$out/admin.json" "$keep/admin.json"
    echo "root admin $email stored: the password is in $keep/admin.json"
  else
    echo "root admin $email stored"
  fi
fi
