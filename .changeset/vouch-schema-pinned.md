---
"@zitadel/server": patch
---

`applyLoginConfig` refuses an application whose `vouch.schema` names a user schema the project does not have with `400` `release.unresolved_reference`, and a vouch for one answers `403` `vouch.not_allowed` instead of `500`.
