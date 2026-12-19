---
"@zitadel/server": minor
"@zitadel/components": patch
---

The OAuth server now serves userinfo, which answers who an access token was
issued for, and the claims of its `profile`, `email`, `address` and `phone`
scopes from the user schema's `x-claim` annotations
([connect a website with a backend](https://preview.zitadel.com/docs/guides/connect-website-backend)).
