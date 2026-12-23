# Agent Instructions — `packages/helm`

The Zitadel Helm chart, published to Artifact Hub. The chart sits at the
package root; its tests are the Go module `github.com/zitadel/nextgen/packages/helm`
(`tests/`), turbo package `helm`.

- Run `turbo run lint --filter=helm`: `helm lint`, a `helm template` render,
  vet, go fix and gofmt. It needs the Helm CLI on PATH.
- Run the K3s tests, which need Docker, with
  `turbo run test:cluster --filter=helm`; copy `.env.example` to
  `.env` first. `turbo run test` skips this package on purpose.
- To test this checkout's server, build a local image and set
  `TEST_IMAGE_LOCAL=true`, which loads it into K3s instead of pulling it.
- Edit `values.yaml` and `values.schema.json` together; regenerate the schema
  with `helm schema -f values.yaml -o values.schema.json --draft 2020 --k8s-schema-version v1.30.0 --bundle --bundle-without-id`.
- Never hand-edit `README.md`: edit `README.md.gotmpl` and run
  `helm-docs --chart-search-root=.`.
- Never hand-edit `tests/assert/zz_generated.go` or `tests/support/zz_generated.go`:
  run `go generate ./tests/...` from the package.
- Set `appVersion` in `Chart.yaml` to the server release whose image the chart
  installs: image tags are exact versions, with no floating major or minor.
- Bump `version` in `Chart.yaml` with every change to the chart. The chart will
  be served from `oci://ghcr.io/zitadel/nextgen/charts/zitadel`; nothing
  publishes it yet.
- Read [skills/zitadel-helm/SKILL.md](skills/zitadel-helm/SKILL.md) before
  deploying the chart or changing how it installs, upgrades or uninstalls.
- MIT, not AGPL ([LICENSING.md](../../LICENSING.md)).

## Naming settings

- Write a setting as a group with dots when its object has two or more
  settings (`service.type`, `deployment.labels`); write a camelCase name only
  for a setting with no siblings (`commonLabels`, `imagePullSecrets`).
- Give every Kubernetes resource the chart renders its own group, with
  `labels`, `annotations` and every field of its spec under the API's name.
- Group the main workload as `deployment`, `pod` and `container`; never prefix
  a name instead (no `deploymentLabels`, no `podLabels`).
- Give each Secret the chart generates its own group (`masterkeySecret`,
  `databaseSecret`, `userFilesSecret`), and the ConfigMap `configMap`.
- Use `enabled` to switch an optional resource on and `create` for one the
  chart can skip (`serviceAccount.create`, `pdb.create`).
- Name a list that adds to a generated one `extra<Thing>`, and one that
  replaces it `custom<Thing>`.
- Reference a Secret as `<thing>Ref` with `name` and `key`, as Kubernetes'
  `secretKeyRef` does.
- Put Zitadel's own settings under `zitadel`: platform settings (log, address,
  telemetry, proxies, certificates) go through environment variables, and
  application settings through the config file.
- Render nothing for a setting left unset, so the server's default applies.
