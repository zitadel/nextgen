---
"@zitadel/server": minor
"@zitadel/cli": minor
---

On a deployment with cells, a new project's region is required and never preselected: the console offers the regions, and `zitadel project create` takes `--residency <cell>`, asks for it at a terminal and refuses any other run without it. The console shows a project's region, which data is kept there and which in the platform's region (one entry when they are the same), and that an unclaimed project is deleted at its claim deadline. The CLI reports `region` and `claim_deadline`.
