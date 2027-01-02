# Examples

Each example is its own Gradle project of this build, with a README that says how to run it. The `api` example checks access tokens on a REST API, the `web` example runs a server-rendered login and logout flow, the `hosted` example uses a hosted session, and the `mcp` example runs a Model Context Protocol server.

Every example uses the `auth` library from `core/`, so the names of its settings come from `ZitadelAuthConfig.fromEnv`. Put the values in a `.env` file next to the example you run; `.env` is never committed.

The library reads Nextgen (ZITADEL v5) by default. The `api` example passes `ZitadelV4Dialect` because it checks ZITADEL v4 tokens.
