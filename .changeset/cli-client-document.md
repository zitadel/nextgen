---
"@zitadel/server": minor
---

The platform project's issuer serves the `zitadel` CLI's client ID metadata document at `/oauth/cli-client.json` and accepts that URL as a client ID, so the CLI can sign a person in to any server, a local or self-hosted one included, without an outside host. The server answers that one URL from memory and never fetches it. The CLI is a public client with a loopback redirect and PKCE, never first-party, so the person always sees the consent step. It signs in where `oauth.client_documents` is on (the default), on the platform issuer only, and is not held to `oauth.client_document_hosts`, which names the outside hosts whose documents may be fetched. Every other URL on the server's own origin still names no client.
