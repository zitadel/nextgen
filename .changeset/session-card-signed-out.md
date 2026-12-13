---
"@zitadel/components": patch
---

`<zitadel-session>` no longer shows "Signed in as" and a sign-out button when nobody is signed in, including after its own sign-out. It shows "You are not signed in." instead, which the new `signed-out` slot replaces.
