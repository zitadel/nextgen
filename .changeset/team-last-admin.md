---
"@zitadel/server": minor
---

Every team keeps an admin. Taking `admin` from a team's last active admin, by setting their role or removing it, removing them from the team, or deleting the user, while other members stay, now answers `409 team.last_admin`; make another member the team's admin first. The last active member may still leave, and is the only one whose admin role cannot be taken while they stay. A team that holds a project keeps answering `409 proj.last_owner` for the same change. Deactivating a team still ends the memberships of the users it owns in other teams, admins included.
