#!/usr/bin/env bash
# Creates the preview instance's `migrator` login, or gives it a new
# password, and stores the matching URL in Secret Manager
# (preview-db-migrator-url). OpenTofu never sees the password, so the state
# never holds it. Cloud SQL makes built-in users members of
# cloudsqlsuperuser, which may create and drop databases.
#
# Run it once after the first apply, and again to rotate. Needs gcloud signed
# in as someone who may change Cloud SQL users and add secret versions in
# zitadel-cloud-preview. Previews pick the new value up on their next deploy.
set -euo pipefail

project=zitadel-cloud-preview
instance=preview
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

# Cloud Run mounts the instance's socket under /cloudsql. With managed
# pooling on, that path lands on the pooler (session mode).
printf 'postgres://migrator:%s@/postgres?host=/cloudsql/%s' "$password" "$connection" |
  gcloud secrets versions add preview-db-migrator-url --project="$project" --data-file=- >/dev/null

echo "migrator login set and its URL stored in preview-db-migrator-url"
