---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": patch
---

A search across projects (`POST /api/v1/platform/search` without `project_id`) no longer lists projects of another cell among `searched_project_ids`, where it found nothing because their data is in that cell. It names them in the new `other_cell_project_ids` and marks every requested type incomplete; search each of them at `POST /api/v1/projects/{project_id}/search`, which reaches its cell. The console's search does this for you, so a search from "All projects" finds users, teams and configuration in every region.

`zitadel project create` names the cell a misdirected create belongs in again, which it read from the wrong place in the server's answer and reported as "another cell".
