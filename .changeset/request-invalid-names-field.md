---
"@zitadel/server": patch
---

A request body the API cannot read is refused as `req.invalid` naming the field it got wrong for a value of the wrong type and for a field the body has no property for too, and a field below the top is named by its whole path, such as `application.name` rather than `name`.
