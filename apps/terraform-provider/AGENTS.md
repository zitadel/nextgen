# Agent Instructions — `apps/terraform-provider`

The Terraform provider `zitadel/zitadel`: Go module
`github.com/zitadel/nextgen/apps/terraform-provider`, turbo package
`terraform-provider`. It builds with `packages/go` through a `replace`.

- Run `turbo run lint test --filter=terraform-provider`: vet, go fix, gofmt,
  the unit tests and the spec check.
- Give every operation the provider calls an entry in `apiCoverage`
  (`internal/provider/spec_coverage_test.go`); a request field the spec gains
  fails `test` until the provider sends it or skips it with a reason.
- Run the acceptance tests against a running server (`pnpm run server`) with
  a Terraform CLI on PATH:
  `TF_ACC=1 ZITADEL_URL=http://localhost:8080 turbo run test:acceptance --filter=terraform-provider`.
- Write the registry docs in the schema's `MarkdownDescription`s, `templates/`
  and `examples/`; never commit rendered docs. `turbo run docs
  --filter=terraform-provider` renders them into `dist/docs`.
- Never put the codename "nextgen" in a description, an example or the docs;
  say Zitadel.
- MIT, not AGPL ([LICENSING.md](../../LICENSING.md)).
