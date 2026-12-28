# Java auth library

- Run `mvn -B verify` here. Tests read `../auth-testdata/vectors` and keep no copies.
- The `auth` artifact (`core/`) has no required dependency; framework and MCP SDK code goes to `servlet/`, `jaxrs/`, `quarkus/` and `mcp/`.
- Behaviour follows `../auth-node`; cookie, record and cache-key formats are shared by all languages.
- `examples/{dropwizard,helidon,quarkus}` boot each framework with the scenario in `examples/frameworks`.
- A new public type of `core/` goes into the `java` section of `../auth-testdata/parity.json`.
- Never publish a package.
