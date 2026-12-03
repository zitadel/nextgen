---
"@zitadel/server": minor
---

The console sends a `viewed_page` event to Zitadel's product analytics each time a page opens, from every server, self-hosted ones included. The event names the kind of page by its route's pattern (`/users/$userId`), never an address, an ID or a search term, and carries the server's version and kind, the screen size, a random ID kept in the browser and, while you are signed in, the SHA-256 of your user ID, never the ID itself; Mixpanel also records the browser's `User-Agent`. Turn it off with `console.analytics.enabled: false` or `NEXTGEN_CONSOLE_ANALYTICS_ENABLED=false`: the console then sends nothing and stores no ID. `/console/runtime.json` carries `analytics` while it is on.
