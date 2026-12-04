---
"@zitadel/server": patch
---

A request body that names no variant, such as `evaluatePolicy` sent `{}` or an unknown `operation`, is now refused with `req.invalid` naming the property it lacks in `details.fields` (`operation`, `kind` or `type`), where the answer named no field before.
