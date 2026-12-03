---
"@zitadel/server": minor
---

A person can disconnect every app at once with `revokeMyConsents` (`DELETE /users/me/consents`), or **Disconnect all apps** on the console's account page: every consent ends, with every refresh token and unredeemed authorization code issued for them, including those of the project's own clients that never asked for consent. A password set for a user by someone else with `setUserPassword` now ends those first-party grants too, not only the consented ones. A refresh grant whose client was deleted, dropped from its release or is no longer admitted ends at its next refresh instead of being refused and kept, so the client asks again if it comes back.
