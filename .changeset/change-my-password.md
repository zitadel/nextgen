---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person changes their password with `PUT /projects/{project_id}/users/me/password`, or sets a first one ([guide](https://preview.zitadel.com/docs/guides/password-policy)). The change signs out their other sessions and, on the platform project, ends their personal access tokens. `GET /projects/{project_id}/users/me/password` now answers `enabled`: whether password sign-in is on.

**Breaking:** `GET /projects/{project_id}/users/me/password` now reads the project's newest primary deployment, and so does `PUT` on the same path, whatever `Origin` the request sends: a change is judged by that release's password policy and sign-in methods. A project with no primary deployment refuses the change with `rel.no_default`. The state read answers `409` with `rel.revoked` when the newest primary deployment's release was revoked. Both password-state reads, this one and `GET /users/{user_id}/password`, can also answer `404` with `proj.not_found` or `rel.not_found`. **Breaking:** `PUT /projects/{project_id}/users/me/password` takes a new request field, `auth_attempt_id`, required when the user has a password, a passkey, or a linked identity provider, including for a first password. Name an attempt on your session that holds a fresh check of each factor type you have enrolled, made in that attempt. A change whose attempt does not prove it answers `409` with `att.unmet_authentication_requirements`, and its details name the `reason` and the `missing_factors` to check again.
