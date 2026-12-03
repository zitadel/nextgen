---
"@zitadel/server": minor
---

Add an existing user to a team with [`createTeamMembership`](https://preview.zitadel.com/docs/reference/api/teams/createTeamMembership), and remove a member with [`deleteTeamMembership`](https://preview.zitadel.com/docs/reference/api/teams/deleteTeamMembership). Both need the `admin` role on the team's project and send a `team.membership.updated` event. The last active member of a team that owns a project cannot be removed.
