---
"@zitadel/sdk-core": minor
---

Export `ZitadelRuntimeError` from `@zitadel/sdk-core/session`, which the Angular route guards throw with the new codes `E_ZITADEL_GUARD_SERVER_RENDER`, `E_ZITADEL_GUARD_HASH_ROUTING`, `E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD` and `E_ZITADEL_GUARD_SESSION_UNKNOWN`. The shared helpers the SDK wrappers use, such as the route guard policy, the widget attribute helpers and the login path check, are marked `@internal` and are not public API.
