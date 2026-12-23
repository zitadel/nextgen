# Agent Instructions — `e2e/oauth`

One lane, `oauth-clients`: the OAuth clients people connect, against the built
server with OAuth on. Run it with
`turbo run oauth-clients --filter=@zitadel/e2e`.

- A client belongs here when its own code is what is under test: a published
  library or SDK, or our CLI. Drive it as its users do and let it find
  endpoints from the server's metadata. A hand-written request tests the
  server, and belongs in the Go suites (`apps/api/internal/oauth`,
  `apps/api/internal/api/integration_test`).
- Each client goes through the same life: sign in through the real login and
  consent step, call as the person, refresh, lose access. What the server
  refuses, and why, is the Go suites'.
- A client that is not the CLI presents a client ID metadata document, as MCP
  hosts do. `scripts/client-documents.mjs` serves one for any name, over
  https; the server trusts its certificate through `SSL_CERT_FILE`, which the
  Playwright config sets.
- The ports are fixed: 8098 for the instance, 8099 for the documents
  (`support/clients.ts`).
- `.zitadel-testing/` holds the project secret and the CLI's home holds
  tokens: keep both out of the results CI uploads.
