---
"@zitadel/server": minor
---

Every token a project seals (project and preview secrets, session cookies, refresh tokens) now names its project in the JWE protected header, as `zitadel_project`. The server sorts a credential by it before decrypting anything: a secret or session cookie of another project than the path names is answered `403` `auth.project_mismatch` at once, and a signed access token whose issuer is not the platform's `401`. `/sessions/me` and `/users/me` still answer a session of another project with `403` `sess.project_mismatch`.

**Breaking:** a sealed token that names no project is refused with `401`, so secrets and sessions issued before this release stop working; start from an empty database. A session of a user homed in a customer project is refused on every other project's path, even where a grant on that project names the user: grants on another project are for people of the platform project.
