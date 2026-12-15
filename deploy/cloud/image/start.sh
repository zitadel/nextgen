#!/bin/sh
# Migrates and seeds the deployment's database, then serves. A preview's
# first start creates its branch's database. A failed migration or seeding
# stops the container, so Cloud Run keeps the old revision serving.
set -eu
nextgen-launcher migrate
nextgen-launcher seed
exec nextgen-launcher "$@"
