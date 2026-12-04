---
"@zitadel/server": minor
---

A person can disconnect every app at once with `revokeMyConsents` (`DELETE /users/me/consents`), or **Disconnect all apps** on the console's account page: every consent ends, with every refresh token and unredeemed authorization code issued for them, including those of the project's own clients that never asked for consent. A password set for a user by someone else with `setUserPassword` now ends those first-party grants too, not only the consented ones. Each ending writes one `auth.token.revoked` event with the reason and the number of grants that ended.
