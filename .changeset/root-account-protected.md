---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/config": minor
---
A deployment can name a root account with `platform.root_user_id` (`NEXTGEN_PLATFORM_ROOT_USER_ID`): the last-resort platform admin. Every seeding makes it a platform admin, and only configuration manages it: no one else may delete it, edit it or set its password or passkeys through the API, which answers `403 user.root_protected`; it still changes itself. The seed and every server start fail when the id is not a user of the platform project. The hosted cloud names its bootstrap admin the root account instead of listing it in `NEXTGEN_PLATFORM_OPERATORS`, and its bootstrap document no longer puts that admin in a team. `bootstrapUserDocument` from `@zitadel/config/bootstrap-user` takes `team_id` as optional.
