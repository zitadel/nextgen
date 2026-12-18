#!/usr/bin/env sh
# Lays out one Next.js app's standalone server as the build context of
# Dockerfile: the traced server, then the static assets and public files
# that `next build` leaves beside it. Run from the repository's root after
# `NEXT_OUTPUT=standalone turbo run build --filter=@zitadel/<app>`.
#
#   deploy/cloud/web/stage.sh <app> <dir>
set -eu

app="$1"
dir="$2"
src="apps/$app"

[ -f "$src/.next/standalone/$src/server.js" ] || {
  echo "stage: $src has no standalone server; build it with NEXT_OUTPUT=standalone" >&2
  exit 1
}
rm -rf "$dir"
mkdir -p "$dir"
cp -a "$src/.next/standalone/." "$dir/"
cp -a "$src/.next/static" "$dir/$src/.next/static"
if [ -d "$src/public" ]; then
  cp -a "$src/public" "$dir/$src/public"
fi
cp deploy/cloud/web/Dockerfile "$dir/Dockerfile"
