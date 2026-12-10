---
"@zitadel/server": patch
---

An identity link can name a source (`app:<application slug>`) instead of an identity provider connection, so an application can link its own users by its own id. Storage only; the import and vouch calls that write such links follow.
