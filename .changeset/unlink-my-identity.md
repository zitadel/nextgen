---
"@zitadel/server": minor
"@zitadel/api": minor
---

The new `DELETE /users/me/identity_links/{link_id}` (`deleteMyIdentityLink`) lets a signed-in person unlink a provider account from their user on their session cookie, with the `id` that `GET /users/me/identity_links` returns. The session must have signed in within the last 15 minutes and since the current password was set, else it answers `403` `user.sign_in_required`, and `<zitadel-my-accounts>` asks the person to sign in again. The last way to sign in cannot be removed: when the account is the only one, with no password the project's user schema lets them use, no passkey and no other linked account, it answers `409` `user.last_sign_in_method` and changes nothing; a link the person does not have answers `404` `user.identity_link_not_found`. The check and the removal run in one transaction under the user's lock, so two removals cannot each leave the other behind. Unlinking ends the person's personal access tokens, as a new password does (`auth.token.revoked` with the new reason `identity_unlinked`), and emits the new `idp.identity_link.deleted`. Their other sessions stay open.
