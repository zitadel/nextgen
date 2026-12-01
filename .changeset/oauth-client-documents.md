---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
"@zitadel/config": minor
---

The platform project's OAuth issuer serves a client that presents the URL of its client ID metadata document as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do: no registration and no secret. The consent step shows the host that publishes the client's name (`step.consent.client.document_host`) and warns of an answer to the person's own device (`loopback`).

**Breaking:** the authorization endpoint's error redirects now carry `iss` (RFC 9207), and the metadata advertises it: a client that compares the whole redirect URL must accept the parameter.
