---
"@zitadel/server": minor
---

Every server now belongs to a cell, set with `NEXTGEN_CELL_ID` (default `local`), and every new project's id names it: `proj_<cell>_<id>`, such as `proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5`. A request whose path names a project of another cell, or an id that names none, is answered `404` before anything is looked up. See [Configuration](https://preview.zitadel.com/docs/quick-start/configuration).

**Breaking:** the database remembers the cell it first started with, and the server refuses to start with a different `NEXTGEN_CELL_ID` (`cell.id_mismatch`). Start from an empty database: ids of earlier projects name no cell and are no longer served. A `--user-file` seed document's `project_id` must name a cell too, such as `proj_local_demo`.
