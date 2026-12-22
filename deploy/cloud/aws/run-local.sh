#!/usr/bin/env bash
# Runs the bundle on this machine as ECS runs it on AWS: bundle.json's
# containers sharing localhost, with the images given in the environment, and
# a throwaway PostgreSQL 18 in Aurora's place. It serves on port 8080.
#
#   SERVER_IMAGE=... CLOUD_FUNCTIONS_IMAGE=... DOCS_IMAGE=... WEBSITE_IMAGE=... \
#     ADMIN_PASSWORD=... deploy/cloud/aws/run-local.sh
#
# Needs Docker on Linux and Node. The containers are named trial-*.
set -euo pipefail
umask 077

here="$(cd "$(dirname "$0")" && pwd)"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
url=http://127.0.0.1:8080

docker run -d --name trial-postgres --network host \
  -e POSTGRES_PASSWORD=local mirror.gcr.io/library/postgres:18 >/dev/null
until docker exec trial-postgres pg_isready -q -h 127.0.0.1; do sleep 1; done

# The server's secrets, as database.tf makes them.
node --input-type=module - "$here/../../../packages/config/bootstrap-user.mjs" >"$out/admin-user.json" <<'EOF'
const { bootstrapUserDocument } = await import(process.argv[2]);
const admin = bootstrapUserDocument({
  project_id: "proj_platform",
  schema_url: "https://zitadel.com/schemas/v1/default-human-user.json",
  user_id: "user_platformadmin",
  email: "admin@zitadel.com",
  password: process.env.ADMIN_PASSWORD,
});
console.log(JSON.stringify(admin));
EOF
database=postgres://postgres:local@127.0.0.1:5432/postgres?sslmode=disable
key="$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=')"
cat >"$out/secrets" <<EOF
CLOUD_DATABASE_URL=$database
CLOUD_MIGRATOR_DATABASE_URL=$database
MASTER_KEY_ID=local
MASTER_KEY_PEM_B64=$(printf '{"kty":"oct","alg":"A256KW","use":"enc","k":"%s"}' "$key" | base64 -w0)
BOOTSTRAP_ADMIN_USER_JSON_B64=$(base64 -w0 "$out/admin-user.json")
EOF

for name in $(jq -r 'keys[]' "$here/bundle.json"); do
  container() { jq -r --arg name "$name" ".[\$name] | $1" "$here/bundle.json"; }
  # Nothing ends TLS here, so the router passes the scheme on as it is.
  container '.environment | del(.ROUTER_FORWARDED_PROTO) | to_entries[] | "\(.key)=\(.value)"' |
    sed "s|__URL__|$url|" >"$out/env"
  if [ "$(container 'has("secrets")')" = true ]; then
    cat "$out/secrets" >>"$out/env"
  fi
  image="$(container .image | tr 'a-z-' 'A-Z_')_IMAGE"
  entrypoint="$(container '.entryPoint[0] // empty')"
  health="$(container '.health // empty | @sh')"
  docker run -d --name "trial-$name" --network host --env-file "$out/env" \
    --memory "$(container .memory)m" ${entrypoint:+--entrypoint "$entrypoint"} \
    ${health:+--health-cmd "$health" --health-interval 5s} \
    "${!image}" >/dev/null
done
