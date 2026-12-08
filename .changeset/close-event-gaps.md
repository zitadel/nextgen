---
"@zitadel/server": minor
---

The events API records what it missed before. Disconnecting one app writes `auth.token.revoked` with the reason `app_disconnected`. Deleting a user records the end of their sessions, tokens and team memberships, and deactivating a team records each membership it removed and each user it deactivated (`user.deactivated`). Creating a user into a team and a person's personal team write `team.membership.updated`. Schemas a create by URL fetches write `schema.created`. Three new event types: `claim.challenge_created` when a project claim starts, `auth.consent.granted` when a person consents to an app, and `auth.request.refused` when a sign-in ends without a code. `user.updated` names the new `schema_id` when a user moves to another schema, and the OAuth endpoints now write `request.api`.
