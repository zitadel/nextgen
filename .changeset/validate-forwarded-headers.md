---
"@zitadel/server": patch
---

The server ignores an `X-Forwarded-Host` that is not a plain `host[:port]`, and an `X-Forwarded-Proto` other than `http` or `https` ([proxy setup](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#behind-a-proxy)).
