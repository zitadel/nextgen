---
"@zitadel/server": minor
---

`importUsers` (`POST /users/import`) brings up to 500 of an app's users into a project per call, with their password hashes in every format the server verifies plus Firebase's scrypt, and links each to `app:<source>` so a second import updates them. Each user is its own transaction with its own status. The MCP endpoint serves a `zitadel-bring-users` skill with a recipe per provider.
