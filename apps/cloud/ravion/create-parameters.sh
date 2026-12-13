#!/bin/sh
# Writes the AWS test environment's own secrets to Parameter Store in
# eu-central-1, where its server tasks read them (nextgen.ravion.yaml):
# a master key and a root admin of its own, minted by setup-secrets.sh, and
# the Axiom OTLP endpoint and headers its telemetry goes to.
#
#   OTEL_EXPORTER_OTLP_ENDPOINT=... OTEL_EXPORTER_OTLP_HEADERS=... \
#     sh apps/cloud/ravion/create-parameters.sh [--force]
#
# Needs the AWS CLI signed in to the account Ravion deploys to (AWS_PROFILE),
# node, jq and the repository's dependencies installed. The files land in
# ~/.zitadel/aws-test/production/; store master-key.jwk and admin.json in
# 1Password ("Nextgen Preview"). --force overwrites parameters that exist.
# Values reach the AWS CLI as files, never as arguments.
set -eu
umask 077

here="$(cd "$(dirname "$0")" && pwd)"
region=eu-central-1
prefix=/nextgen/aws-test
out="$HOME/.zitadel/aws-test"
overwrite=
[ "${1:-}" = "--force" ] && overwrite=--overwrite

: "${OTEL_EXPORTER_OTLP_ENDPOINT:?set OTEL_EXPORTER_OTLP_ENDPOINT to the Axiom OTLP endpoint production uses}"
: "${OTEL_EXPORTER_OTLP_HEADERS:?set OTEL_EXPORTER_OTLP_HEADERS to the Axiom headers production uses}"
command -v aws >/dev/null 2>&1 || { echo "create-parameters: the AWS CLI is required" >&2; exit 69; }
aws sts get-caller-identity --query Account --output text >/dev/null

dir="$out/production"
if [ ! -e "$dir/master-key.jwk" ]; then
  OP_VAULT= sh "$here/../setup-secrets.sh" --skip-vercel --out "$out" production
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
printf '%s' "$OTEL_EXPORTER_OTLP_ENDPOINT" >"$tmp/endpoint"
printf '%s' "$OTEL_EXPORTER_OTLP_HEADERS" >"$tmp/headers"
tr -d '\n' <"$dir/master-key.id" >"$tmp/key-id"

put() { # name type file
  aws ssm put-parameter --region "$region" --name "$prefix/$1" --type "$2" \
    --value "file://$3" $overwrite --tags Key=EnvironmentGivenId,Value=aws-test \
    --output text >/dev/null 2>"$tmp/err" || {
      if grep -q ParameterAlreadyExists "$tmp/err"; then
        echo "$prefix/$1 exists; --force overwrites it"
      else
        cat "$tmp/err" >&2; exit 1
      fi
      return 0
    }
  echo "$prefix/$1 written"
}
# --tags and --overwrite exclude each other: tag only new parameters.
[ -n "$overwrite" ] && put() {
  aws ssm put-parameter --region "$region" --name "$prefix/$1" --type "$2" \
    --value "file://$3" --overwrite --output text >/dev/null
  echo "$prefix/$1 overwritten"
}

put MASTER_KEY_ID String "$tmp/key-id"
put MASTER_KEY_PEM_B64 SecureString "$dir/master-key.b64"
put BOOTSTRAP_ADMIN_USER_JSON_B64 SecureString "$dir/admin-user.b64"
put OTEL_EXPORTER_OTLP_ENDPOINT String "$tmp/endpoint"
put OTEL_EXPORTER_OTLP_HEADERS SecureString "$tmp/headers"
