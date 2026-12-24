#!/usr/bin/env bash
# Fills one cell's secrets (cells.tf) in Secret Manager. OpenTofu never sees
# the values, so its state holds none of them.
#
#   deploy/cloud/cells-trial/set-secrets.sh CELL_ID [--email ADDR]
#   deploy/cloud/cells-trial/set-secrets.sh CELL_ID --join-token <TOKEN_FILE
#
# The first form, once per cell after `tofu apply`:
#   - a `zitadel` login on the cell's instance with a new password, and its
#     URL (cells-<id>-db-url);
#   - a new master key in the server's config file (cells-<id>-config);
#   - for the platform's built-in cell, the root account's bootstrap
#     document (cells-<id>-root-user, a password hash; the password goes to
#     ~/.zitadel/cloud/cells-trial/admin.json).
# Run it again after a failure: it sets a new database password and keeps a
# master key and a root account that are stored already.
# The second form stores the one-time join token the platform gave the
# cell (POST /api/v1/platform/cells, from a platform admin's console
# session: README.md, "Run it"), read from stdin, as cells-<id>-join-token.
#
# Needs gcloud signed in to the try-out's project (PROJECT, default
# zitadel-cloud-preview) and, for the root account, the workspace's node
# dependencies. Nothing here prints a secret.
set -euo pipefail
umask 077

usage() {
  echo "usage: $0 CELL_ID [--email ADDR | --join-token]" >&2
  exit 64
}

[ $# -ge 1 ] || usage
cell="$1"
shift
case "$cell" in [a-z][a-z0-9]*) ;; *) usage ;; esac
project="${PROJECT:-zitadel-cloud-preview}"
case "$project" in zitadel-cloud-staging | zitadel-cloud-production)
  echo "the cells try-out never runs in $project" >&2
  exit 1
  ;;
esac
email=admin@zitadel.com
join=
while [ $# -gt 0 ]; do
  case $1 in
    --email) email="${2:-}"; shift 2 || usage ;;
    --join-token) join=1; shift ;;
    *) usage ;;
  esac
done

repo="$(cd "$(dirname "$0")/../../.." && pwd)"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

add() { # secret file
  gcloud secrets versions add "cells-${cell}-$1" --project="$project" --data-file="$2" >/dev/null
}

stored() { # secret: whether it has a version that is not destroyed
  local versions
  versions="$(gcloud secrets versions list "cells-${cell}-$1" --project="$project" \
    --filter='NOT state:DESTROYED' --limit=1 --format='value(name)')" || exit 1
  [ -n "$versions" ]
}

if [ -n "$join" ]; then
  cat >"$out/join-token"
  [ -s "$out/join-token" ] || { echo "no join token on stdin" >&2; exit 1; }
  add join-token "$out/join-token"
  echo "join token of $cell stored"
  exit 0
fi

instance="cells-${cell}"
connection="$(gcloud sql instances describe "$instance" --project="$project" --format='value(connectionName)')"
api="https://sqladmin.googleapis.com/v1/projects/${project}/instances/${instance}/users"
password="$(openssl rand -base64 48 | tr -dc 'A-Za-z0-9' | head -c 40)"
# The access token goes in a header file and the password in a request body,
# never on a command line.
token="$(gcloud auth print-access-token)"
printf 'Authorization: Bearer %s\n' "$token" >"$out/authorization"
call() {
  printf '{"name":"zitadel","password":"%s"}' "$password" | curl -fsS -X "$1" \
    -H "@$out/authorization" \
    -H "Content-Type: application/json" \
    --data-binary @- "$2" >"$out/operation.json"
}
if curl -fsS -H "@$out/authorization" "${api}/zitadel" >/dev/null 2>&1; then
  call PUT "${api}?name=zitadel"
else
  call POST "${api}"
fi
# The answer is an operation under way. The wait fails when the operation
# does, so a URL whose password was never set is not stored.
operation="$(node -e 'process.stdout.write(JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8")).name ?? "")' "$out/operation.json")"
[ -n "$operation" ] || { echo "Cloud SQL named no operation for the login of $cell" >&2; exit 1; }
gcloud sql operations wait "$operation" --project="$project" >/dev/null
# Cloud Run mounts the instance's socket under /cloudsql. The server keeps
# its tables in the zitadel_nextgen schema of the database.
printf 'postgres://zitadel:%s@/zitadel?host=/cloudsql/%s' "$password" "$connection" >"$out/db-url"
add db-url "$out/db-url"
echo "database login of $cell set and its URL stored"

# server.master_keys comes only from a config file. An AES-256 key wrap, as
# base/set-secrets.sh mints. A new key makes the cell's data unreadable, so
# one that is stored stays.
if stored config; then
  echo "master key of $cell kept"
else
  key="$(node -e 'process.stdout.write(JSON.stringify({kty: "oct", alg: "A256KW", use: "enc",
    k: require("node:crypto").randomBytes(32).toString("base64url")}))')"
  cat >"$out/nextgen.yaml" <<YAML
server:
  generate_master_key: false
  master_keys:
    cells-trial-${cell}:
      use_for_encryption: true
      private_key: '${key}'
YAML
  add config "$out/nextgen.yaml"
  echo "master key of $cell stored"
fi

# The platform's built-in cell is the first in urlmap.json.
platform="$(node -e 'process.stdout.write(require(process.argv[1]).cells[0].id)' "$repo/deploy/cells/urlmap.json")"
if [ "$cell" = "$platform" ]; then
  keep="$HOME/.zitadel/cloud/cells-trial"
  if stored root-user; then
    echo "root account kept: its password is in $keep/admin.json of the machine that stored it"
  else
    node "$repo/apps/cloud/admin-document.mjs" --email "$email" --out "$out" >/dev/null
    # The password first: once the document is stored, nothing else has it.
    mkdir -p "$keep"
    cp "$out/admin.json" "$keep/admin.json"
    add root-user "$out/admin-user.json"
    echo "root account $email stored: the password is in $keep/admin.json"
  fi
fi
