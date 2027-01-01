# @zitadel/auth

Authentication for Node and web runtimes: web login, sessions, logout, route guards, API and MCP protection, and service tokens.

## Commands

- `pnpm run test`: unit tests with coverage.
- `turbo run test:e2e --filter=@zitadel/auth`: end-to-end specs, after a build; `test` runs them too. They need Docker and start the mock OAuth 2 server with `spec/navikt/config.json`.
- `pnpm run typecheck` and `pnpm run build`.

## Frameworks

- Express 4 and 5 use `toNodeHandler` and `toNodeMiddleware` of `@zitadel/auth/node`, tested in `test/node/node-handler.test.ts`.
- Fastify 5 uses `toFastifyHook` as an `onRequest` hook, `toFastifyRoutes` for routes that take a Fetch handler, and `fastifyContext`, all of `@zitadel/auth/fastify`, tested in `test/fastify/fastify-handler.test.ts`.
- H3 2 and Hono 5 take the `Request` of the framework, tested in `spec/middleware.spec.ts`.
- `docs/frameworks.md` names only frameworks that a test proves.
- A framework that needs more than this gets its own package, `@zitadel/auth-<framework>`. The main package gets no runtime dependency for a framework. A framework may be an optional peer of its own subpath export when the adapter imports only its types, as Fastify does.

## Rules

- `node:` imports live only in `src/node/` and `src/telemetry/`.
- Related types share one file. Each source file has one mirrored test file in `test/`.
- Public names start with `Zitadel`. `test/index.test.ts` lists the names that all libraries share.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the Go, Rust and PHP libraries. Change them together.
- A change of a public name, a setting or an error code changes `docs/`, `SKILL.md` and `public-api.json`.
