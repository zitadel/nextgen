---
"@zitadel/server": patch
---

An authenticated request answers one database round trip sooner: the permission check reads the active permission catalog in the same query instead of looking it up first.
