# @zitadel/auth

Authentication for Node and web runtimes: web login, sessions, logout, route guards, API and MCP protection, and service tokens.

## Commands

- `pnpm run test`: unit tests with coverage.
- `pnpm run test:e2e`: end-to-end specs. They need Docker and start the mock OAuth 2 server with `../auth-testdata/navikt/`.
- `pnpm run typecheck` and `pnpm run build`.

## Rules

- `node:` imports live only in `src/node/` and `src/telemetry/`.
- Related types share one file. Each source file has one mirrored test file in `test/`.
- Public names start with `Zitadel`. `../auth-testdata/parity.json` lists the names that all libraries share.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the Go, Rust and PHP libraries. Change them together.
- A change of a public name, a setting or an error code changes `docs/`, `SKILL.md` and `public-api.json`.
