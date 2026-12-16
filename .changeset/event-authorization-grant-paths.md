---
"@zitadel/server": minor
---

Events a person of the platform writes on a project now record how they were allowed: `metadata.authorization.path` is `direct` for a role granted to them on the project, `team` for a role granted to one of their teams, and `owning_team` for their role on the team that holds the project, beside `platform_admin`.

**Breaking:** an SDK older than this version refuses events that carry the new values; upgrade the SDK with the server.
