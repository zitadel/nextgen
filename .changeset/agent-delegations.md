---
"@zitadel/server": minor
---

Delegations record who may act for a user. A consent creates or renews one (`dlg_…`), the consent row names it, and revoking a consent ends its delegation chain. A delegation records the login config version it was given under, and undoing that version revokes it and its chain with reason `config_undone`. New events `authz.delegation.created` and `authz.delegation.revoked` open the `authz` event category. A confidential client may now declare the grant types `client_credentials`, `urn:ietf:params:oauth:grant-type:token-exchange` and `urn:ietf:params:oauth:grant-type:jwt-bearer`; the token endpoint serves them in a later change.
