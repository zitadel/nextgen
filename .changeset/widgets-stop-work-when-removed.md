---
"@zitadel/components": patch
---

`<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` cancel their requests when removed from the page, so a late answer no longer navigates the browser or shows an error, and a widget moved in the page picks up where it left off.
