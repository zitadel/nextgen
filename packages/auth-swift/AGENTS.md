# zitadel-auth for Swift

Authentication for server-side Swift: web login, sessions, logout, route guards, API and MCP protection with ZITADEL.

## Commands

Run them from this directory.

- `swift test`: the tests.
- `swift build`: in each adapter folder, `examples` and `examples/mcp` too.
- `make spec`: the end-to-end specs in `spec/`, against the mock OAuth server. They need Docker.
- `make docs`: the API pages.
- `make check` in `examples/mcp`: the to-do demo. It needs Docker.

## Frameworks

- Hummingbird 2 and the official MCP Swift SDK are run by the specs; Vapor 4 is compiled only.
- The adapter middlewares serve `auth.routes()` and load the session; adapter guards give `protect`.

## Rules

- `ZitadelAuth` depends on swift-crypto and the system libcurl (`Sources/CZitadelCurl`) only. Framework and MCP packages live in the adapter folders.
- Public names start with `Zitadel`. Basenames are unique, so files are `<Module><File>.swift`.
- Test data is written in the test that uses it. No test reads files from outside this package.
- A spec belongs to one behavior of the library and uses `spec/Tests/Fixture.swift` for the server and the app.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the other libraries. Change them together.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-swift` runs the `make` targets of those names in `.devcontainer/`, as CI does; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
