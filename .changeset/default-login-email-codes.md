---
"@zitadel/server": minor
"@zitadel/config": minor
"@zitadel/components": patch
"@zitadel/testing": minor
---

A new project's login now verifies the email after sign-up with a mailed code, and offers "Forgot password?" on the password step, which resets the password by code (and the authenticator app's code for a user who has one). Until the project has an email provider, the codes land in its dev inbox, so sign-up still works locally with no mail set up ([guide](https://preview.zitadel.com/docs/guides/email)). The platform project keeps signing up without a code. `@zitadel/testing` adds `zitadel.devInboxCode()`, `enterCode()` and a `verificationCode` option on `registerWithPassword` for the new step.
