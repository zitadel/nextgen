---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

Adds custom domains: `zitadel domain add <hostname>` answers the TXT record that proves a hostname, `zitadel domain verify <id>` looks for it, and [`domains.hosted_login: true`](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md) serves the project's login on it, as the OAuth issuer `https://<hostname>`. Without public DNS, set `domains.require_dns_proof: false`. `zitadel project update <id> --passkey-domain <domain>` makes one passkey work on every subdomain.
