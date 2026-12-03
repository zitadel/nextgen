---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

The OAuth server issues refresh tokens: a client whose `grant_types` list `refresh_token` asks for `offline_access`, the consent screen shows it, and the token endpoint answers `grant_type=refresh_token` with a new access token and the refresh token that replaces the old one. The `auth.token.issued` and `auth.token.revoked` events of a refresh grant name its client in `client_id`. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth).

A grant to a client the person consented to lasts until it is ended, and signing out does not end it: the person revoking that consent (the Console's **Connected apps**), their deactivation, a password set for them, or a replaced refresh token used again ends it, and unused it expires two weeks after its last refresh; the access tokens its refreshes issue end with it. A grant to a client the person was never asked about, such as a first-party client, ends with the session it was given in, as before. A password set ends both kinds and records `auth.token.revoked` with `type` `refresh_grant`.

**Breaking:** the token endpoint refuses a `resource` that is not the one the authorization request named, with `invalid_target`; it ignored the parameter before, so send the same value in both requests or leave it out of the token request. Its response now carries `scope` whenever the request was granted one. The `reason` of an `auth.request.exchange.failed` event has a new value, `resource_mismatch`.
