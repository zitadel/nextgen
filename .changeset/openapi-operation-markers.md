---
"@zitadel/server": minor
"@zitadel/api": minor
---

The OpenAPI document marks three facts on its operations, so a client can tell them without guessing from a method or a name: `x-zitadel-read-only` on a `POST` that changes nothing (a query, the search, a policy evaluation), `x-zitadel-plane: app` on an operation an application's backend calls while a user signs in, and `x-zitadel-returns-secret` on one whose response carries a credential. `@zitadel/api/generated/operations` carries them as `readOnly`, `plane` and `returnsSecret`.
