---
"@zitadel/components": patch
---

`<zitadel-logout>` renders only for a signed-in visitor. While the session loads, and when there is no session or it cannot be read, the avatar menu renders nothing instead of an empty avatar with a Sign out button for nobody.
