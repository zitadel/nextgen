---
"@zitadel/server": patch
---

The approval page finds the approval's issuer at its RFC 8414 metadata location (`<origin>/.well-known/oauth-authorization-server<path>`), so signing in to review works for a project issuer. The person an agent acts for now gets `apv.self` with a message that someone else must approve, instead of the generic `apv.forbidden`.
