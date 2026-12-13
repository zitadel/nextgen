#!/usr/bin/env bash
set -euo pipefail
cd "$RUNNER_TEMP"
curl --fail --silent --show-error --location --retry 3 \
  https://github.com/planetscale/cli/releases/download/v0.362.0/pscale_0.362.0_linux_amd64.tar.gz -o pscale.tar.gz
echo 'e1d10825a6818aab7d7e3dd13008b7852a95657dc37fb9643eecc4e1b1fd2689  pscale.tar.gz' | sha256sum -c -
mkdir -p pscale-bin
tar -xzf pscale.tar.gz -C pscale-bin pscale
echo "$RUNNER_TEMP/pscale-bin" >> "$GITHUB_PATH"
