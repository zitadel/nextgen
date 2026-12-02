---
"@zitadel/server": minor
"@zitadel/api": minor
---

The OAuth server remembers a person's consent for 90 days: a client on the web is asked once for what it asks, a client on the person's device is asked each time with their last answer ticked, and `listMyConsents` and `revokeMyConsent` list and end a person's consents. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth#what-your-users-are-asked).
