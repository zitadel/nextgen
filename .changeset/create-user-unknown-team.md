---
"@zitadel/server": patch
---

`POST /users` with a `team_id` that names no team of the user's project answers `400 user.invalid`, not `500 internal`.
