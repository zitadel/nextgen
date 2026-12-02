---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

The OAuth server issues refresh tokens: a client whose `grant_types` list `refresh_token` asks for `offline_access`, the consent screen shows it, and the token endpoint answers `grant_type=refresh_token` with a new access token and the refresh token that replaces the old one. The `auth.token.issued` and `auth.token.revoked` events of a refresh grant name its client in `client_id`. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth).

**Breaking:** the token endpoint refuses a `resource` that is not the one the authorization request named, with `invalid_target`; it ignored the parameter before, so send the same value in both requests or leave it out of the token request. Its response now carries `scope` whenever the request was granted one. The `reason` of an `auth.request.exchange.failed` event has a new value, `resource_mismatch`.
