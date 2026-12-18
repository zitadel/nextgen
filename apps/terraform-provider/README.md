# Zitadel Terraform Provider

The Terraform provider `zitadel/zitadel` for this generation of Zitadel. It manages projects, the configuration
releases and deployments they serve, and their users, teams, role assignments and variables, through the Zitadel API.

Versions 0.x carry the version of the Zitadel release they ship with. Zitadel v4 and earlier use version 3 of the
provider, from [zitadel/terraform-provider-zitadel](https://github.com/zitadel/terraform-provider-zitadel).

## Versions

The provider is published as `zitadel/zitadel`, the registry address the provider for Zitadel v4 and earlier already
holds versions 1.0.0 to 3.x under. So the provider's version follows the product's with its major raised by 4:

| Zitadel | Provider |
| --- | --- |
| 0.x.y (preview) | 0.x.y |
| 1.x.y (GA, [ADR 074](../../docs/adrs/074-preview-releases-on-0x.md)) | 5.x.y |
| 2.x.y | 6.x.y |

Minor and patch stay the product's, and the major matches the Go client's module path (`go.zitadel.com/zitadel/v5`
at 1.x). 4.x is never published, so it is not mistaken for the provider of Zitadel v4. Terraform orders 0.x below the
old provider's 3.x, so a configuration on 0.x pins it (`~> 0.11`); from 5.0.0 on, the newest version is this
provider's again.

| Resource | What it manages |
| --- | --- |
| `zitadel_project` | A project: the boundary of a product's users, sessions and configuration |
| `zitadel_project_origin` | An origin pattern the project accepts requests from |
| `zitadel_variable` | A project variable or secret, referenced by documents as `${{ NAME }}` |
| `zitadel_release` | An immutable release built from the `.zitadel/` documents: schemas, flows, connections, applications, policies, branding, OAuth settings |
| `zitadel_deployment` | Makes a release live on the project's primary origins or on preview URLs |
| `zitadel_user` | A user, whose attributes satisfy a user schema |
| `zitadel_team`, `zitadel_team_membership` | Teams, such as customers, and their members |
| `zitadel_role_assignment` | A user's or team's `viewer`, `editor` or `admin` role on a project |

Data sources: `zitadel_project`, `zitadel_user` (by ID or identifier) and `zitadel_team` (by ID or name).

[`examples/`](examples) holds an example of each; the registry docs are rendered from the schema, the examples and
[`templates/`](templates).

## Developing

```sh
turbo run lint test --filter=terraform-provider   # vet, fix, gofmt, unit tests, the check against the API spec
turbo run build --filter=terraform-provider       # dist/terraform-provider-zitadel
turbo run docs --filter=terraform-provider        # dist/docs

# The acceptance tests, against a running server (pnpm run server) and a Terraform CLI on PATH:
TF_ACC=1 ZITADEL_URL=http://localhost:8080 turbo run test:acceptance --filter=terraform-provider
```

To use a local build, point Terraform at `dist/` with a
[development override](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers)
for `registry.terraform.io/zitadel/zitadel`.
