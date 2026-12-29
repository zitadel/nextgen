---
"@zitadel/server": minor
"@zitadel/api": minor
---

A cell creates projects and claims a signed-in person's on the platform. On a deployment with cells `POST /projects?residency=` names the cell and is required (`proj.residency_required`); `GET /platform/residencies` lists cells. A project read answers the project's `residency`.

**Breaking:** `createProject` answers a required `claimed`, and the Go client's `CreateProject` takes params.
