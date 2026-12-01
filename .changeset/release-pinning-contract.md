---
"@zitadel/server": minor
"@zitadel/config": minor
---

The API contract for release pinning: `createFlow` (`POST /flows`) takes an optional `X-Zitadel-Release` header naming the release an app was built against, and every flow response names the release that serves it in `X-Zitadel-Release`. A release sets how many earlier deployments a pin may still reach with `keep` in `.zitadel/pinning/pinning.json`, deployments list them in `pin_list`, and `flow.pin_not_served` is specified for a pin that is not served. The server does not serve pins yet. See [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow).
