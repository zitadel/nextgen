---
"@zitadel/server": minor
---

The console shows when the server runs without its OAuth authorization server (`oauth.enabled` off, the default). Project settings then show **Off on this server** over the origins, with no issuer URL or metadata link, the deploy and rollback drawers note that an enabled release takes effect once the server enables OAuth, and no change warns about issuers stopping, since none answers. `/console/runtime.json` carries the switch as `oauth_enabled`.
