---
"@zitadel/cli": minor
---

`zitadel application create` declares a confidential web Application under `.zitadel/applications/` with a minted opaque `client_id` and a `${{ <SLUG>_WEB_CLIENT_SECRET }}` variable reference, enables local OAuth settings when needed, and suggests `variable set … --secret` then preview/deploy. `--preset spa` and `--preset native` are Coming soon. `--application-env-file` is removed.
