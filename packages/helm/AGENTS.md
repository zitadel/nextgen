# Agent Instructions — `packages/helm`

The Zitadel Helm chart, published to Artifact Hub. The chart sits at the
package root; its tests are the Go module `github.com/zitadel/nextgen/packages/helm`
(`tests/`), turbo package `helm`.

- Run `turbo run lint --filter=helm`: `helm lint`, a `helm template` render,
  vet, go fix and gofmt. It needs the Helm CLI on PATH.
- Run the K3s lanes, which need Docker, with
  `turbo run test:smoke test:acceptance --filter=helm`; copy `.env.example` to
  `.env` first. `turbo run test` skips this package on purpose.
- Edit `values.yaml` and `values.schema.json` together; regenerate the schema
  with `helm schema -f values.yaml -o values.schema.json --draft 2020 --k8s-schema-version v1.30.0`.
- Never hand-edit `README.md`: edit `README.md.gotmpl` and run
  `helm-docs --chart-search-root=.`.
- Never hand-edit `tests/assert/zz_generated.go` or `tests/support/zz_generated.go`:
  run `go generate ./tests/...` from the package.
- Set `appVersion` in `Chart.yaml` to the server release whose image the chart
  installs: image tags are exact versions, with no floating major or minor.
- Bump `version` in `Chart.yaml` with every change to the chart. The chart will
  be served from `oci://ghcr.io/zitadel/nextgen/charts/zitadel`; nothing
  publishes it yet.
- MIT, not AGPL ([LICENSING.md](../../LICENSING.md)).
