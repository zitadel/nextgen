---
"@zitadel/server": minor
"@zitadel/api": minor
---

`searchProject` (`POST /projects/{project_id}/search`) searches one project at the project's own path, which a deployment with cells routes to the project's cell. `/platform/search` with `project_id` naming another cell's project now answers `421 cell.misdirected` on every server, and the console searches a selected project at its own path.
