---
"@zitadel/server": patch
"@zitadel/api": patch
---

`POST /users?team_id=` now refuses a deactivated team with `400 user.invalid`. Adding a member at the same moment as the team or the user is deactivated, or the user is deleted, no longer leaves an active membership behind. The bootstrap user import now refuses a user file that names a deactivated team.
