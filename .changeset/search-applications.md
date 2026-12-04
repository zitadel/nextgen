---
"@zitadel/server": minor
---

`POST /search` ([Search](https://preview.zitadel.com/docs/reference/api/search)) finds applications: `types: ["application"]` matches an application's `slug` and the `name` of its newest revision, or its id, and a result is titled by the name with the slug beneath. An access token issued for a person needs `application.read` to search them. The applications that exist are indexed when the server upgrades. The console's search lists applications too, and opens one on its page.
