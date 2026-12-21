---
"@zitadel/sdk-tanstack-start": patch
---

Document that `ensureAuthenticated` answers `503` to a client that calls the server function over HTTP, and that TanStack Router answers `500` when the same server function is awaited in `beforeLoad` or a loader during a server-rendered page load.
