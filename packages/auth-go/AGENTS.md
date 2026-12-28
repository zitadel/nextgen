# auth-go

The Go auth library of Zitadel, module `go.zitadel.com/auth`.

- `gin/`, `gin/spec/`, `spec/` and `examples/` are modules of their own. A test run in this folder does not enter them, so run `GOWORK=off go vet ./... && GOWORK=off go test ./...` in each.
- `spec/` and `gin/spec/` need Docker. It runs the mock OAuth 2 server with the settings in `../auth-testdata/navikt/`.
- Related types share one file, with one test file beside it.
- `../auth-testdata/layout.json` lists every source file and test case. Change it with every new one; the `parity` task of `auth-testdata` checks it.
- Public names are listed in `../auth-testdata/parity.json`. Change it with every new name.
- One main module holds login, API protection, MCP (`policy/` for the policy of an MCP server, `client/` for connecting to MCP servers), monitoring (`otelauth/`) and the `net/http` middleware. It depends on the official MCP Go SDK and OpenTelemetry. Tokens and keys are read by our own code (`jose/`, `internal/jwk/`), with the same steps as the other libraries.
- A framework gets a module of its own, such as `gin/`, so that only its users depend on it. Do not add a module for anything else, and do not add a framework to the main module.

## Supported frameworks

- `net/http`, and any router that takes `func(http.Handler) http.Handler`, is built in: `auth.ZitadelAuth.Routes` and `guard.Middleware`.
- Gin is in `gin/` (module `go.zitadel.com/auth/gin`, package `ginauth`): `ginauth.Register` and `ginauth.Require`. Its example is `gin/examples/web`.
- A new framework module also needs a line in `go.work`, in `GO_MODULES` of `scripts/release-libraries.mjs`, in the `docs` target of the `Makefile`, a `turbo.json`, and a row in the README table.

Run `golangci-lint run` with `.golangci.yml`. After a change of an exported name, run `PARITY_UPDATE=1 go test -run Parity .` with `GOWORK=off`. When a feature changes, change `docs/` and `SKILL.md` too.
