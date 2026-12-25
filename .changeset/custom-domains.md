---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

Adds custom domains, the hostnames a project's login is to be served on: `zitadel domain add <hostname>` answers the TXT record that proves the hostname, and `zitadel domain verify <id>` looks for it. Nothing is served on them yet. A self-hosted server without public DNS skips the proof with [`domains.require_dns_proof: false`](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md).
