---
"@zitadel/components": patch
---

`<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` no longer act on a sign-in or sign-out that answers after they were removed from the page: they do not exchange a handoff or navigate the browser. A widget that is only moved in the page keeps working, and so does one that a host's own `zitadel-login-complete` or `zitadel-signout` listener removes.
