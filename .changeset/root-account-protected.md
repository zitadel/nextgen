---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/config": minor
---

A deployment can name a root account with `platform.root_user_id` (`NEXTGEN_PLATFORM_ROOT_USER_ID`): a user of the platform project that only it can change. Nobody else may delete it, edit it, set its password or passkeys, end its sessions, add it to a team, grant it a role, or let it accept an invitation; those calls answer `403 user.root_protected`, and a grant by its email address answers `202` as for an address no user has. It holds no personal access token or OAuth token: an authorization request it signs in for is answered `access_denied`, a refresh grant it already holds ends at its next use, the API takes no access token issued for it, and no Cross App Access connection signs in as it. The seed and every server start fail when the id is not a user of the platform project. The hosted cloud names its bootstrap admin the root account, and its bootstrap document no longer puts that admin in a team. `bootstrapUserDocument` from `@zitadel/config/bootstrap-user` takes `team_id` as optional.
