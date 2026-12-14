---
"@zitadel/server": patch
---

Authenticated API requests make fewer database round trips: permission checks read the active catalog and platform-operator status in one query and share memoized decisions across gates within a request.
