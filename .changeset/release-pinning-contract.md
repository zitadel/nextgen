---
"@zitadel/server": minor
"@zitadel/config": minor
---

`createFlow` (`POST /flows`) serves the release an app pins in the `X-Zitadel-Release` header while the newest deployment on its origin still lists it; a release's `pinning` settings set how many earlier deployments stay listed with `keep`. Any other pin gets the newest deployment and records `flow.pin_not_served`. Every flow response names its release in `X-Zitadel-Release`. See [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow).
