---
"@zitadel/server": minor
"@zitadel/cli": minor
---

On a deployment with cells, the console picks a new project's region, sets a platform team's default region, and shows a project's region, which data is kept there and which in the platform's region, and that an unclaimed project is deleted at its claim deadline. `zitadel project create --residency <cell>` creates the project in that cell as you, and reports `region` and `claim_deadline`; without it, the project goes to your team's default cell.
