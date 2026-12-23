#!/usr/bin/env bash
# Keeps the one comment cloud-preview.yml writes on a pull request: the first
# deploy creates it and later runs edit it, so a pull request holds one
# preview comment however often it is pushed. The body comes on stdin.
# COMMENT_MARKER names another comment to keep the same way
# (vercel-preview-comment.sh).
#
#   cloud-preview-comment.sh <pull request number> [edit]
#
# With "edit", a pull request without the comment gets none (a close before
# the first deploy finished).
set -euo pipefail

pr="$1" mode="${2:-}"
marker="<!-- ${COMMENT_MARKER:-cloud-preview} -->"
body="$marker
$(cat)"

ids="$(gh api --paginate "repos/$GITHUB_REPOSITORY/issues/$pr/comments?per_page=100" \
  --jq ".[] | select(.user.login == \"github-actions[bot]\" and (.body | startswith(\"$marker\"))) | .id")"
id="${ids%%$'\n'*}"

if [ -n "$id" ]; then
  gh api -X PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id" -f body="$body" >/dev/null
elif [ "$mode" != edit ]; then
  gh api "repos/$GITHUB_REPOSITORY/issues/$pr/comments" -f body="$body" >/dev/null
fi
