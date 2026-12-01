---
"@zitadel/components": patch
---

`<zitadel-logout>` renders only for a signed-in visitor. While the session loads, when there is no session or it cannot be read, and once signed out without a `post-sign-out-url`, the avatar menu renders nothing instead of an empty avatar with a Sign out button for nobody.
