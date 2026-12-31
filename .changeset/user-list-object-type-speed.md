---
"@zitadel/server": patch
---

Listing users with a `schema_object_type` `equals` filter is now fast for a type few users have, also in a project with many users. `not_equals` is faster when it excludes most users.
