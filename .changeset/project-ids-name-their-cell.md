---
"@zitadel/server": minor
---

Every server now belongs to a cell, set with `NEXTGEN_CELL_ID` (default `local`), and every new project's id names it: `proj_<cell>_<id>`, such as `proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5`. A request whose path names a project of another cell, or an id that names none, is answered `404` before anything is looked up. See [Configuration](https://preview.zitadel.com/docs/quick-start/configuration).

**Breaking:** the database remembers the cell it first started with, and the server refuses to start with a different `NEXTGEN_CELL_ID` (`cell.id_mismatch`). An `all` server keeps serving the projects an earlier release created, whose ids name no cell, as its default cell's (`local`); no other cell serves them. A `--user-file` seed document's `project_id` must name a cell too, such as `proj_local_demo`.
