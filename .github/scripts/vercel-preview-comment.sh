#!/usr/bin/env bash
# Writes the pull request comment that says where a Vercel preview serves
# each of the repo-root vercel.json's services (vercel-preview-comment.yml).
#
#   vercel-preview-comment.sh <commit>
#
# Does nothing until the commit has both a finished preview and an open pull
# request it heads: whichever comes second starts the run that comments. A
# deployment that finishes after a newer push heads none, so it never
# overwrites the newer one's comment.
set -euo pipefail

sha="$1"
repo="repos/$GITHUB_REPOSITORY"

pr="$(gh api "$repo/commits/$sha/pulls" --jq "[.[] | select(.state == \"open\"
  and .head.sha == \"$sha\" and .head.repo.full_name == \"$GITHUB_REPOSITORY\")][0].number // empty")"
if [ -z "$pr" ]; then
  echo "No open pull request at $sha."
  exit 0
fi

url=""
for id in $(gh api "$repo/deployments?sha=$sha&per_page=100" --jq '.[]
  | select(.creator.login == "vercel[bot]" and (.environment | startswith("Preview"))) | .id'); do
  url="$(gh api "$repo/deployments/$id/statuses" --jq '[.[]
    | select(.state == "success" and (.environment_url | test("^https://cloud-[a-z0-9]+-zitadel\\.vercel\\.app$")))][0].environment_url // empty')"
  [ -z "$url" ] || break
done
if [ -z "$url" ]; then
  echo "No finished preview of $sha yet."
  exit 0
fi

# The branch's address stays the same across pushes, and OAuth and MCP answer
# on it alone (docs/runbooks/cloud.md, "Layout"). GitHub is told only the
# deployment's own, so ask the server, whose MCP metadata names its public base.
resource="$(curl -fsS --retry 5 --retry-all-errors --max-time 30 \
  -H "x-vercel-protection-bypass: $VERCEL_AUTOMATION_BYPASS_SECRET" \
  "$url/.well-known/oauth-protected-resource/api/v1/mcp" | jq -er .resource)"
base="${resource%/api/v1/mcp}"

build="$(gh api "$repo/commits/$sha/statuses?per_page=100" --jq '[.[]
  | select(.context == "Vercel" and .state == "success")][0].target_url // empty')"

# The rows follow vercel.json's rewrites. go-import has none: it answers only
# on go.zitadel.com.
COMMENT_MARKER=vercel-preview .github/scripts/cloud-preview-comment.sh "$pr" <<EOF
### Vercel preview

**$base**

| Service | Open | Also serves |
| --- | --- | --- |
| Website | [\`/\`]($base/) | \`/changelog\` and the other public pages |
| Console | [\`/console/\`]($base/console/) | |
| Docs | [\`/docs\`]($base/docs) | everything under it |
| API server | [\`/api/v1/openapi.json\`]($base/api/v1/openapi.json) | \`/api/*\`, \`/oauth/*\`, \`/.well-known/oauth-*\`, \`/idp/*/callback\` |
| MCP endpoint | \`$resource\` | part of the API server, for an MCP client |
| Schemas | [\`/schemas/v1/user-schema.json\`]($base/schemas/v1/user-schema.json) | \`/schemas/v1/*\` |
| Cloud functions | no page to open | \`/cloud/*\`, \`/telemetry/mixpanel/*\` |

Shows \`${sha:0:12}\` ([this commit's own address]($url)${build:+, [build and logs]($build)}). The addresses above stay the same and move to each push once it is built.

Vercel asks for a login with access to the project. The branch keeps its own database across pushes, until the pull request closes.
EOF
