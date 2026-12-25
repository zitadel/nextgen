---
"@zitadel/server": patch
---

When a person unticks a permission on the consent screen that they had granted an app before, the app's earlier access ends and it continues with only what the person granted now. The same app on another device has to sign in again. `listMyConsents` and `auth.consent.granted` now name every scope the person granted, those that are asked about at every sign-in included. An app whose client metadata document is gone, or that the project no longer admits, loses its access at its next refresh and has to ask the person again. `auth.token.revoked` has two new reasons for this: `scopes_declined` and `client_not_admitted`.
