---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
"@zitadel/config": minor
---

The platform project's OAuth issuer serves a client that presents the URL of its client ID metadata document as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do: no registration and no secret. The [consent step](https://preview.zitadel.com/docs/reference/api/flows/createFlow) shows who publishes the client's name. Set `oauth.client_documents` (`NEXTGEN_OAUTH_CLIENT_DOCUMENTS`) to `false` to admit registered clients only.

**Breaking:** the authorization endpoint's error redirects now carry `iss` (RFC 9207), and the metadata advertises it: a client that compares the whole redirect URL must accept the parameter.
