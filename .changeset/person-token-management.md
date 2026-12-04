---
"@zitadel/server": minor
"@zitadel/api": minor
---

A person's token, an access token issued for them or one of their personal access tokens, now reaches the operations only a project secret could call, each at the role its handler asks: `querySessions`, `getSession`, `revokeSession`, `listProjectPreviews`, `removeProjectPreview`, `listDeploymentVariables`, `setVariables`, `deleteVariable`, `publishSchema`, `publishFlowDefinition`, `publishBranding`, `publishPolicy`, `publishIdp`, `listIdpRevisions`, `publishApplication`, `rotateApplicationClientSecret`, `createRelease`, `buildRelease`, `setUserPassword` and `deactivateTeam`. Each is an MCP tool for a person's token with its scope. `setUserPassword` now takes the new `user.set_password` scope instead of `user.write`. On the reserved platform project, a person writes its sign-in configuration (schemas, flows, branding, policies, variables, releases, identity providers, applications) only as a platform operator, unless the configuration names no operator. `createProjectClaim`, `getProjectClaimStatus` and `queryProjects` stay with the project secret.
