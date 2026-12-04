---
"@zitadel/server": minor
"@zitadel/config": minor
---

`createFlow` (`POST /flows`) serves the release an app requests in `X-Zitadel-Release` while the newest deployment on its origin retains it, unless the flow answers an authorization request. A release's `release_retention` `keep` sets how many earlier deployments stay retained. An unserved request gets the release the flow would get without it and records `flow.requested_release_not_served`. Responses name the serving release. See [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow).
