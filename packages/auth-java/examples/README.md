# Examples

Each example is its own Maven module with a README that says how to run it. The `api` example checks access tokens on a REST API, the `web` example runs a server-rendered login and logout flow, the `hosted` example uses a hosted session, and the `mcp` example runs a Model Context Protocol server.

Every example uses the `auth` library from `core/`, so the names of its settings come from `ZitadelAuthConfig.fromEnv`. Put the values in a `.env` file next to the example you run; `.env` is never committed.
