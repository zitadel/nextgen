# zitadel-auth for Swift

Authentication for server-side Swift: web login, sessions, logout, route guards, API and MCP protection with ZITADEL.

## Commands

Run them from this directory.

- `swift test`: the tests, with every shared vector.
- `swift build`: in each adapter folder and `examples/mcp` too.
- `make check` in `examples/mcp`: the to-do demo. It needs Docker.

## Rules

- `ZitadelAuth` depends on swift-crypto only. Framework and MCP packages live in the adapter folders.
- Public names start with `Zitadel`. Basenames are unique, so files are `<Module><File>.swift`.
- The test files and test case names are those of `../auth-testdata/layout.json`.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the other libraries. Change them together.
