#!/usr/bin/env bash
# Apply one OpenTofu root under infra/ and print only a summary.
#
# Used by the apply jobs of .github/workflows/infra.yml. The repository and its
# Actions logs are public, so the log keeps only which resources changed (ids
# dropped) and, on failure, the error text.
#
# Usage: infra-apply-root.sh <root>   e.g. aws/preview, datadog/org
set -uo pipefail

root="${1:?usage: infra-apply-root.sh <root>}"
dir="infra/$root"
log="${RUNNER_TEMP:-/tmp}/apply-${root//\//-}.log"

rc=0
tofu -chdir="$dir" init -input=false >/dev/null || exit $?
tofu -chdir="$dir" apply -auto-approve -no-color >"$log" 2>&1 || rc=$?
# Resource ids are dropped. Errors come last in the log; from the first one on
# every non-blank line is kept, so the provider's detail (the API's answer)
# shows.
awk '/^(│ )?Error/ { err = 1 }
     err && !/^[[:space:]│]*$/ { print; next }
     /^Apply complete|: (Creating|Modifying|Destroying|Creation complete|Modifications complete|Destruction complete)/ { print }' "$log" \
  | sed -E 's/\[id=[^]]*\]//' || true
rm -f "$log"
exit "$rc"
