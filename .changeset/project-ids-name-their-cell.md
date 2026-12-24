---
"@zitadel/server": minor
---

Every server now belongs to a cell, set with `NEXTGEN_CELL_ID` (default `local`), and every new project's id names it: `proj_<cell>_<id>`, such as `proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5`. A request whose path names a project of another cell, or an id that names none, is answered `404` before anything is looked up. See [Configuration](https://preview.zitadel.com/docs/quick-start/configuration).

**Breaking:** this release cannot migrate the data of an earlier one. Start it on an empty database, then create your projects, users and secrets again. On the database of an earlier release, existing projects are missing from their owners' project lists and everyone is signed out of the console.

**Breaking:** the database remembers the cell it first started with, and the server refuses to start with a different `NEXTGEN_CELL_ID` (`cell.id_mismatch`). A `--user-file` seed document's `project_id` must name a cell too, such as `proj_local_demo`.
