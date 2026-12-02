---
"@zitadel/server": minor
"@zitadel/api": minor
---

The OAuth server remembers a person's consent for 90 days: a client on the web is not asked again for scopes the person answered, unless it names one that returns a credential, a client on the person's device is asked each time with their last answer ticked, and `listMyConsents` and `revokeMyConsent` list and end a person's consents. `oauth.consent_skip` (`NEXTGEN_OAUTH_CONSENT_SKIP`, on by default) turns the skip off, so every client is asked with the person's last answer ticked; the hosted cloud runs with it off until people can revoke a consent from the Console. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth#what-your-users-are-asked).
