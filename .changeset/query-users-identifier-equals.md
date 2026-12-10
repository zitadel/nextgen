---
"@zitadel/server": minor
---

`POST /users/query` takes `equals` on the `identifier` filter, so an agent finds a user by their whole email in one call. Like `starts_with` it ignores case and is answered from the same index; before, `starts_with` was the only operation and an exact lookup answered 400. `contains` is still refused, because no index answers it.
