---
"@zitadel/server": patch
---

A create refused in a deployment with cells names the cells to choose from, a draining one left out. A schedule whose period is shortened, such as `NEXTGEN_CELL_UNCLAIMED_DELETION_PERIOD`, runs within the new period instead of waiting for the run the old one planned. An IdP callback on the path without a project sends on only a state whose project is an id a server mints. A project secret without its cell's prefix is told to add it, not `401`.
