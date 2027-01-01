# auth-go

The Go auth library of Zitadel, module `go.zitadel.com/auth`.

- `gin/`, `echo/`, `fiber/`, `gin/spec/`, `spec/` and `examples/` are modules of their own. A test run in this folder does not enter them, so run `GOWORK=off go vet ./... && GOWORK=off go test ./...` in each.
- `spec/` and `gin/spec/` need Docker. It runs the mock OAuth 2 server with the settings in `testdata/config.json` of each module.
- Related types share one file, with one test file beside it.
- One main module holds login, API protection, MCP (`policy/` for the policy of an MCP server, `client/` for connecting to MCP servers), monitoring (`otelauth/`) and the `net/http` middleware. It depends on the official MCP Go SDK and OpenTelemetry. Tokens and keys are read by our own code (`jose/`, `internal/jwk/`), with the same steps as the other libraries.
- A framework gets a module of its own, such as `gin/`, `echo/` or `fiber/`, so that only its users depend on it. Do not add a module for anything else, and do not add a framework to the main module.

## Supported frameworks

- `net/http`, and any router that takes `func(http.Handler) http.Handler`, is built in: `auth.ZitadelAuth.Routes` and `guard.Middleware`.
- Gin is in `gin/` (module `go.zitadel.com/auth/gin`, package `ginauth`): `ginauth.Register` and `ginauth.Require`. Its example is `gin/examples/web`.
- Echo is in `echo/` (module `go.zitadel.com/auth/echo`, package `echoauth`) and Fiber in `fiber/` (module `go.zitadel.com/auth/fiber`, package `fiberauth`), with the same names. Their examples are `echo/examples/web` and `fiber/examples/web`. The Echo and Fiber adapters enforce a guard's body limit themselves, after the guard passes, and keep refusals away from the handler: the app's error handler gets a `*Refusal`, and a handler never runs for a refused request.
- A new framework module also needs a place in `MODULES` of the `Makefile`, in the `docs` target of the `Makefile`, and a row in the README table. The modules are outside `go.work`, so run Go with `GOWORK=off`.

Run `golangci-lint run` with `.golangci.yml`. When a feature changes, change `docs/` and `SKILL.md` too.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-go` runs the `make` targets of those names in `.devcontainer/`, as CI does; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
