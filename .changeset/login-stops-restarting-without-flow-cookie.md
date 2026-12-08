---
"@zitadel/components": patch
---

A `<zitadel-login>` whose flow cookie the browser did not send (`flow.cookie_invalid`) no longer starts a fresh flow, which looped on every submit when the browser never sends the cookie, as from a cross-site frame. It now asks the user to reload the page or open the sign-in page in its own tab. A flow cookie that expired (`flow.cookie_expired`) still starts a fresh flow.
