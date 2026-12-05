---
"@zitadel/server": patch
---

On a multi-region CockroachDB with super regions (POC), tokens, sessions, refresh grants, the user row, memberships and the scope index keep their voters in their residency and get a non-voting copy in every region of the other residency. A credential or access check served there reads the copy, at most about 4 s stale, instead of the home region; a request's user status is read from the copy first, too.
