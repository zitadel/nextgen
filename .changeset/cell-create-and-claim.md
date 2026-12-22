---
"@zitadel/server": minor
"@zitadel/api": minor
---

A cell creates projects and claims a signed-in person's on the platform. `POST /projects?residency=` picks the cell, or the team's new `default_residency`, whose cell a create without `residency` is redirected to (`307`); `GET /platform/residencies` lists cells.

**Breaking:** `createProject` answers a required `claimed`, and the Go client's `CreateProject` takes params.
