---
"@zitadel/server": patch
---

A create refused in a deployment with cells says what to do next. A signed-in create that names no residency while the team's default is another cell's is told to send it again with `?residency=<cell>`. A create that names a residency with only the console's session is told that it takes a person's token. An anonymous create that reaches a draining cell directly is told to use the deployment's address. A schedule whose period is shortened, such as `NEXTGEN_CELL_UNCLAIMED_DELETION_PERIOD`, runs within the new period instead of waiting for the run the old one planned. An IdP callback on the path without a project sends on only a state whose project is an id a server mints.
