---
"@zitadel/server": minor
---

The new `oauth.first_party_clients` setting names the clients the platform project's issuer signs people in to without asking for consent, such as the deployment's own Console and CLI ([Configuration](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md)). On that issuer an application's `first_party` flag no longer skips consent; every other project's issuer keeps it.

**Breaking:** a client of the platform project's issuer whose application is marked `first_party` now asks the person for consent. List its client ID in `oauth.first_party_clients` to keep skipping it.
