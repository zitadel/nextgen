---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/api": minor
"@zitadel/config": minor
"@zitadel/testing": minor
---

A deploy is now one step: `zitadel deploy` applies `.zitadel/` and it is live, and `GET /projects/{project_id}/configuration` answers which revision serves which origins. To roll back, deploy the earlier files; each document reuses its earlier revision, and a policy gets a new revision with the same rules. See [Deploy changes](https://preview.zitadel.com/docs/guides/deploy).

**Breaking:** the release, deployment and preview operations are gone from the API, project and platform alike (`buildRelease`, `createRelease`, `getRelease`, `listReleases`, `revokeRelease`, `createDeployment`, `getDeployment`, `listDeployments`, `listDeploymentVariables`, `rollbackDeployment`, `listProjectPreviews`, `removeProjectPreview`), and so are the CLI commands `zitadel release`, `zitadel deployment`, `zitadel preview` and `zitadel variable resolve`. Deploy with `zitadel deploy` or `PUT /projects/{project_id}/configuration`; read what is live with `zitadel api getConfiguration`; roll back with `git revert` and a deploy; test the live policies with `zitadel policy test --live` in place of `--release`. `zitadel pull` takes no target and rebuilds the schemas and login flows the project serves. `zitadel deploy --json` prints `revision` in place of `release_id`, `content_hash` and `deployment_id`, and `deploy --dry-run --json` no longer prints `targets`. Nothing creates previews any more: a preview already deployed keeps serving until it expires, or until you remove its preview pattern. The console shows the live configuration in place of releases and deployments. The Terraform provider replaces `zitadel_release` and `zitadel_deployment` with one `zitadel_configuration` resource that applies the documents; after upgrading, `terraform state rm` the old resources before the first plan, then `terraform import zitadel_configuration.<name> <project_id>`. The test kit's `bootstrap` deploys with the same one request.
