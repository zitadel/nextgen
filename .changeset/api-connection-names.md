---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/config": minor
---

Finishes renaming identity providers to connections. `publishConnection` takes its document under `connection` instead of `idp`, and a release bundle lists connections under `connections` instead of `idps`, as does the Terraform `zitadel_release` resource. New connections get `conn_` ids, their revisions `connrev_` and identity links `connlink_`; connections created before keep their `idp_` ids. The events are `connection.created`, `connection.updated` and `connection.identity_link.created`, on entity types `connection` and `identity_link`; the scopes are `connection.read` and `connection.write`; the error codes are `conn.*`, such as `conn.not_found` and `conn.issuer_taken`, the prefix of the ids, as `app.*` is for applications. Delegations name their connection in `connection_id` instead of `idp_id`, also as the filter field, and a delegation a new revision ends is revoked with the reason `connection_revised`. Search answers a connection with the type `connection`. The connection meta-schema is `connection.json`. The CLI keeps connections in `.zitadel/connections/` instead of `.zitadel/idps/`: move an existing project's files there. A release's pointer kind stays `idp`, and `idp_hint` keeps its name, since other OAuth servers use it.
