#!/bin/sh
# Serves. A preview (CLOUD_MIGRATE_ON_START=1) migrates and seeds its
# database first, and its first start creates its branch's database; a
# failed migration or seeding stops the container, so Cloud Run keeps the
# old revision serving. Staging and production migrate and seed in their
# release job before the server rolls (deploy/cloud/release/), so starting
# or scaling out never runs DDL; the launcher then has the server refuse a
# database without its migrations (--require-schema).
set -eu
if [ "${CLOUD_MIGRATE_ON_START:-}" = "1" ]; then
  nextgen-launcher migrate
  nextgen-launcher seed
fi
exec nextgen-launcher "$@"
