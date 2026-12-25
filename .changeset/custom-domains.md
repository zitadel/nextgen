---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

Adds custom domains: `zitadel domain add <hostname>` answers the TXT record that proves a hostname, and `zitadel domain verify <id>` looks for it. With [`domains.hosted_login: true`](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md) the server serves the project's login on it. It is off by default. Without public DNS, set `domains.require_dns_proof: false`.
