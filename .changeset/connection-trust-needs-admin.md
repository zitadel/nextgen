---
"@zitadel/server": minor
---

Changing the endpoints or the client of a published connection, publishing a new one that names its endpoints itself, and setting, changing or dropping an `id_jag` block now need the `admin` role on the project. An `editor` still adds other connections and changes the rest of one.

**Breaking:** An editor who makes one of these changes, with `publishConnection` or with `zitadel deploy`, gets a `403`. Let an admin or the project secret make it, or give them the `admin` role.
