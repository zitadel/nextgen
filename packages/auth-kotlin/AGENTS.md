# Kotlin auth library

- Run `make lint build test` here. Each test keeps its own data.
- The `core` module (`core/`) depends only on Kotlin's standard library. Ktor is `compileOnly` there: the Ktor adapter lives in
  its `ktor` package and the application brings Ktor. Add no module for a framework; MCP SDK code goes to `mcp/`.
- Behaviour follows `../auth-node`; cookie, record and cache-key formats are shared by all languages.
- Never publish a package.
- Use the JDK's own crypto. Add no JOSE library.
- Never hand-edit the Gradle wrapper; regenerate it with `gradle wrapper`.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-kotlin` runs `make lint`, `make build` and `make test` in `.devcontainer/`; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
