---
"@zitadel/server": minor
"@zitadel/api": minor
---

Preview: a project can have logins. A login names the flows a set of URLs runs, the connections it offers, whether it uses the project's branding, and policies that tighten the project's own (a stricter password minimum, fewer client hosts, a sign-up challenge); a login can never loosen them. `GET/POST /projects/{project_id}/logins`, `GET /logins/{slug}`, `GET /logins/{slug}/revisions` and `POST /logins/{slug}/rollback` read, save, list the history of and revert a login. With the new `live_config.enabled` server setting, nothing is released or deployed: every request is served the newest revision of everything, a save is live on the next request, and a sign-in already in progress reads policies live on every step, so a tightened policy applies to it at once. The setting is off by default.
