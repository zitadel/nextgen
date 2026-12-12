---
"@zitadel/server": minor
---

**Breaking:** the platform operator is called the platform admin everywhere (ADR 099 §6 step 3). The refusal reason `operators_only` is now `platform_admins_only`, and the authorization path in event metadata (`metadata.authorization.path`) is `platform_admin` instead of `platform_operator`; a migration renames it in stored events. The configuration key `platform.operators` keeps its name until configuration stops granting platform admins (ADR 098).
