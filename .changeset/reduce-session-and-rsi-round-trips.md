---
"@zitadel/server": patch
---

Session CSRF and logout endpoints now validate session liveness in the same database query as token introspection, resource-scope lookups within a project run in one query instead of two, and empty user sub-resource pages skip redundant user-existence checks after authorization already confirmed the user.
