---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

A project can be created in a data residency, such as `eu` or `us`: `createProject` takes an optional `residency`, and a project read shows the one it was created in, which cannot be changed. The new public `GET /platform/residencies` lists the residencies a server offers and whether a create must name one. Zitadel Cloud requires one; a self-hosted server offers none, keeps every project where it runs and refuses a `residency` with `proj.residency_unsupported`. A missing one where it is required is `proj.residency_required` and an unknown one `proj.residency_unknown`, both listing the residencies in `details`. `zitadel setup` and `zitadel env add` take `--residency`; on a terminal they ask with nothing chosen, because the residency cannot be changed later, and a run with nobody to ask fails with `E_VALIDATION` naming the values. A local server is never asked about.
