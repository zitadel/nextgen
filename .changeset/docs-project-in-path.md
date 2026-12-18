---
"@zitadel/api": patch
"@zitadel/cli": patch
"@zitadel/components": patch
"@zitadel/testing": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-tanstack-start": patch
---

The docs, the READMEs and the `zitadel-cli` skill name every operation by the path the server serves since the project moved into the path: `/projects/{project_id}/…` for a project's operations and `/platform/…` for the platform's own, such as personal access tokens. The quickstart's and the API reference's `curl` examples, the personal access token guide and the SDK proxy page called paths that now answer `404`.

`zitadel api --help` shows a path that exists (`/projects/proj_…/users/user_…/teams`) and says a path names its project. A `404` with `req.not_found` from `@zitadel/api` now says the client and the server are likely different versions, in either direction: an app on an SDK released before this change calls paths the server has moved.
