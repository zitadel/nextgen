---
"@zitadel/server": minor
---

Every team keeps an admin. Taking `admin` from a team's last active admin, by setting their role or removing it, or removing them from the team while other members stay, now answers `409 team.last_admin`; make another member the team's admin first. The last active member may still leave. A team that holds a project keeps answering `409 proj.last_owner` for the same change.
