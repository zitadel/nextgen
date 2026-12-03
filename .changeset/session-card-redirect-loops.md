---
"@zitadel/components": patch
---

`<zitadel-session>` no longer reloads forever when its `post-sign-out-url` is its own page, written with or without a trailing slash (`/account` on `/account/`, or the reverse) or with its query parameters in another order. It also no longer navigates when the visitor was sent to it from the target or from the card's own page, judged by the referrer, so a target that redirects back to the card's page (for example `post-sign-out-url="/"` where `/` sends the visitor to `/account`) ends with the card rendering nothing instead of a redirect loop.