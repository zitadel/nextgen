---
"@zitadel/server": minor
---

The console shows when the server runs without its OAuth authorization server (`oauth.enabled` off, the default). Project settings then show **Off on this server** in place of each primary origin's issuer URL and metadata link, the deploy and rollback drawers mark a release with OAuth on as off on this server, and no change warns about issuers stopping, since none answers. `/console/runtime.json` carries the switch as `oauth_enabled`.
