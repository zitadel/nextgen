---
"@zitadel/server": minor
"@zitadel/api": minor
---

**Breaking:** the operations behind the login config are gone from the API: `createRelease`, `listReleases`, `getRelease`, `buildRelease`, `revokeRelease`, `createDeployment`, `listDeployments`, `getDeployment`, `rollbackDeployment`, `listDeploymentVariables`, `listProjectPreviews`, `removeProjectPreview`, and the per-kind writes `publishSchema`, `publishPolicy`, `publishBranding`, `publishFlowDefinition`, `publishIdp` and `publishApplication`. Set schemas, flow definitions, policies, branding, IdP connections, applications and OAuth settings with `applyLoginConfig`; the per-kind reads stay. The `deployment` expand of the removed list is gone with it.
