---
"@zitadel/server": minor
---

A project can hold its own authorization model: the login config takes `authorization.model` (OpenFGA DSL 1.1, with refusals that name the line and column), `writeRelations`, `queryRelations` and `getAuthorizationModel` manage relations with the new `authorization.read` and `authorization.write` scopes, and `checkRelation` answers a project client whether a user, a team's members or a client hold a relation. A model change that would orphan stored relations is refused with `409 azm.in_use`. The MCP endpoint serves a `zitadel-authorization` skill.
