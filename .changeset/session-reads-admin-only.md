---
"@zitadel/server": minor
---

A session is now read and revoked by its own user, an admin of its project and the deployment's operators; `POST /sessions/query` lists a project's sessions to its admins only. `GET /events` and `GET /events/{event_id}` answer the IP and user agent a request came from (`metadata.client.ip`, `metadata.client.user_agent`) only to an admin of the project.

**Breaking:** a viewer or an editor of a project no longer reads where a request came from in its events: both fields are absent from what they read. A project secret is unaffected, as it administers its own project. Give someone who needs these fields the admin role on the project.
