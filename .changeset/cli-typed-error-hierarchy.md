---
"@zitadel/cli": patch
---

More errors now carry facts about the failure in the `details` of `--json` output, and a failing `zitadel doctor --json` check now includes `code` and `hint` for more kinds of failure.
