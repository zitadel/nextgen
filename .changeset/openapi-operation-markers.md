---
"@zitadel/server": minor
"@zitadel/api": minor
---

The OpenAPI document marks three facts on its operations, so a client can tell them without guessing from a method or a name: `x-zitadel-read-only` on a `POST` that changes nothing (a query, the search, a policy evaluation), `x-zitadel-plane: app` on an operation an application's backend calls while a user signs in, and `x-zitadel-returns-secret` on one whose response carries a credential. `@zitadel/api/generated/operations` carries them as `readOnly`, `plane` and `returnsSecret`.

Eight operations whose summary still named an earlier operation name now open with the verb of their `operationId`: `deleteGrant` is "Delete a grant", `listVariables` and `listDeploymentVariables` are "List …", `setVariables` is "Set a project's variables", `createProjectClaim` is "Create a project claim", `publishIdp` and `publishApplication` are "Publish …", and `search` is "Search resources", since it searches the resources of projects and not the projects.
