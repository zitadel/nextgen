---
"@zitadel/components": patch
---

A `<zitadel-login>` whose flow cookie is missing (`flow.cookie_invalid`) starts one fresh flow and asks the user to start again, as before. If the cookie is missing again, as in a cross-site frame that blocks it, the login now asks the user to allow cookies for the site, instead of starting a fresh flow on every submit.
