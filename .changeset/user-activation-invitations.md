---
"@zitadel/server": minor
"@zitadel/config": minor
"@zitadel/components": minor
---

Add `user_activation` invitations and the invite login flow (`purpose=invite`) so admins can mint a copy-link that opens the app login for an existing user to establish a password or passkey, including a user of the platform. `<zitadel-login purpose="invite">` captures `#token=` from the URL, auto-redeems the hidden invitation field, and continues at the password step.
