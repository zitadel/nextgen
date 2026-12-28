# Java auth library

- Run `mvn -B verify` here. Each test keeps its own data.
- The `auth` artifact (`core/`) has no required dependency. Servlet and Jakarta REST code is in its `servlet` and `jaxrs`
  packages, with `provided`, optional APIs that no other package may use. Add no module for a framework; MCP SDK code goes to `mcp/`.
- Behaviour follows `../auth-node`; cookie, record and cache-key formats are shared by all languages.
- Never publish a package.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-java` runs the `make` targets of those names in `.devcontainer/`, as CI does; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
