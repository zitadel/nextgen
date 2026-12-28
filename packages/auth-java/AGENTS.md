# Java auth library

- Run `mvn -B verify` here. Tests read `../auth-testdata/vectors` and keep no copies.
- The `auth` artifact (`core/`) has no required dependency. Servlet and Jakarta REST code is in its `servlet` and `jaxrs`
  packages, with `provided`, optional APIs that no other package may use. Add no module for a framework; MCP SDK code goes to `mcp/`.
- Behaviour follows `../auth-node`; cookie, record and cache-key formats are shared by all languages.
- A new public type of `core/` goes into the `java` section of `../auth-testdata/parity.json`.
- Never publish a package.
