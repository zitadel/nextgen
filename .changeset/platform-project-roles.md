---
"@zitadel/server": minor
---

**Breaking:** the platform project has no roles of its own (ADR 099 §3). Nobody is given `admin`, `editor` or `viewer` on it and no team holds it: its admins are exactly the platform admins. Where a deployment names no platform admin, the platform project's admins no longer stand in for one; refusals that only a platform admin passes say to name one in `platform.root_user_id` or `platform.operators`. The platform project's secret holds no admin role. New: `GET`, `PUT` and `DELETE /teams/{team_id}/memberships/{user_id}/role` (and their `/platform/teams/...` twins) read, set and take away a member's role on a team (`admin`, `editor` or `viewer`), with the new `team_membership.write` scope; only an active member holds one, and the last active admin of a team that holds a project keeps `admin` until another member holds it (`409 proj.last_owner`).
