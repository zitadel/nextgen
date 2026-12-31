---
"@zitadel/server": minor
---

The API's reserved permissions for sending a project's events out are now `destination.read`, `destination.write` and `destination.delete`. No endpoint uses them yet.

**Breaking:** `webhook.read`, `webhook.write` and `webhook.delete` are gone. A client that names one of them when it signs somebody in to the API, or when it refreshes its token, is refused with `invalid_scope`: ask for the new names, or leave them out. A grant that already holds an old name keeps working and loses only that name.
