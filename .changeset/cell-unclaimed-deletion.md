---
"@zitadel/server": minor
"@zitadel/api": minor
---

A cell deletes projects nobody claimed 14 days after creation, recording `project.expired` and telling the platform. `NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW` sets the window and `NEXTGEN_CELL_UNCLAIMED_DELETION_DRY_RUN` only logs. `createProject` answers `claim_deadline` for an unclaimed project.
