#!/usr/bin/env bash
# The PHP auth libraries' unit tests with the lowest and with the newest
# allowed dependency versions, on the PHP that is on PATH (ci.yml). It works on
# a copy, so the checkout keeps its lock files.
set -euo pipefail

repo="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cp -R "$repo/packages/auth-php" "$repo/packages/auth-testdata" "$work/"

export COMPOSER_ROOT_VERSION=dev-main

for package in "$work/auth-php" "$work/auth-php/laravel" "$work/auth-php/symfony"; do
  cd "$package"
  for bound in --prefer-lowest --prefer-stable; do
    composer update "$bound" --no-interaction --no-progress
    composer test
  done
done
