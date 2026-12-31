---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

Adds custom domains: `zitadel domain add <hostname>` answers the DNS record that proves a hostname, `zitadel domain verify <id>` looks for it, and [`domains.hosted_login: true`](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md) serves the project's login on it, as the OAuth issuer `https://<hostname>`. Only the login answers there: an API call is refused with `req.wrong_host`, which names the API's address, and a project's answer names all its addresses (`api_url`, `mcp_url`, `login_url`, `issuer`). A local server takes names such as `shop.localhost`. With `domains.projects_domain` set, `zitadel domain add` without a hostname gives a claimed project a name under that domain. Without public DNS, set `domains.require_dns_proof: false`. `zitadel project update <id> --passkey-domain <domain>` makes one passkey work on every subdomain.
