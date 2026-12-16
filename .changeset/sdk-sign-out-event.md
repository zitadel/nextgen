---
"@zitadel/sdk-core": patch
---

The `zitadel-signout` event from `signOut()` now bubbles, as the one from the widgets does, and `signOut()` no longer makes a page with the Zitadel components read the session twice.
