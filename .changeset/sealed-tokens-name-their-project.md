---
"@zitadel/server": minor
---

Every token a project seals (project and preview secrets, session cookies, refresh tokens) now names its project in the JWE protected header, as `zitadel_project`. The server sorts a credential by it before decrypting anything: a secret or session cookie of another project than the path names is answered `403` `auth.project_mismatch` at once, and a signed access token whose issuer is not the platform's `401`. `/sessions/me` and `/users/me` still answer a session of another project with `403` `sess.project_mismatch`.

**Breaking:** a sealed token that names no project is refused with `401`, except on the path of a project an earlier release created, whose id names no cell: an `all` server upgraded from such a release keeps taking the secrets and sessions it issued for those projects. A session of a user homed in a customer project is refused on every other project's path, even where a grant on that project names the user: grants on another project are for people of the platform project.
