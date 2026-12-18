---
"@zitadel/sdk-core": minor
---

Export `awaitsProject()` from `@zitadel/sdk-core/session`, which says whether a snapshot is the `session.no_project` answer, `userStoreOf()`, which returns the user store of a session store: the page's user store for the page's session store, and one shared view for any other, and `proxyPathAttr()` and `flagAttr()` from `@zitadel/sdk-core/config`, which every widget wrapper uses to write its `proxy-path` and boolean attributes, and `assertLoginPath()` from `@zitadel/sdk-core/middleware`, which every server SDK now calls to refuse a login path that could leave the site. `@zitadel/sdk-core/session` also exports `ZitadelRuntimeError`, which the Angular route guards throw with the new codes `E_ZITADEL_GUARD_SERVER_RENDER`, `E_ZITADEL_GUARD_HASH_ROUTING`, `E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD` and `E_ZITADEL_GUARD_SESSION_UNKNOWN`.
