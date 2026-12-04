---
"@zitadel/server": minor
"@zitadel/config": minor
---

`createFlow` (`POST /flows`) accepts an `X-Zitadel-Release` header naming the release an app was built against, and every flow response names the release that serves it in `X-Zitadel-Release`. Pins and `.zitadel/releases/pinning.json` take effect in a later release; until then the newest deployment serves every flow. See [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow).
