---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

Cells enroll with the platform and sign every call they make to it (ADR 103 §7). `POST /api/v1/platform/cells` (`createCell`) adds a cell, `pending`, with its id, jurisdiction and URL, and answers its one-time join token, shown once, which works for 15 minutes; like making a platform admin, only a platform admin calls it, from their own console session signed in within the last 15 minutes (a token answers `401`). `GET /api/v1/platform/cells` (`listCells`, scope `platform.read`) lists the cells, never a token; `zitadel platform cell list` lists them from the CLI. A shape the server refuses answers `400 cell.invalid`, an id it has `409 cell.already_exists`. Adding, joining and a cell's newer key are recorded in the platform project as `cell.created`, `cell.joined` and `cell.key_added`. The server-to-server join, key rotation and signed assertions are in place but not yet served by any server role.
