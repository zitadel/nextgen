# auth-go

The Go auth library of Zitadel, module `go.zitadel.com/auth`.

- `mcpauth/`, `ginauth/`, `ginauth/spec/`, `otelauth/`, `spec/` and `examples/` are modules of their own. A test run in this folder does not enter them, so run `GOWORK=off go vet ./... && GOWORK=off go test ./...` in each.
- `spec/` and `ginauth/spec/` need Docker. It runs the mock OAuth 2 server with the settings in `../auth-testdata/navikt/`.
- Related types share one file, with one test file beside it.
- Public names are listed in `../auth-testdata/parity.json`. Change it with every new name.
- The module depends on `go-jose` only. A dependency for one framework or tool goes into its own module.

Run `golangci-lint run` with `.golangci.yml`. After a change of an exported name, run `PARITY_UPDATE=1 go test -run Parity .` with `GOWORK=off`. When a feature changes, change `docs/` and `SKILL.md` too.
