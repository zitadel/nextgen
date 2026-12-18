---
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": patch
---

Renames the CLI's sign-in commands. `zitadel auth-method sso enable --provider google` is now `zitadel connection add google`, and `zitadel auth-method sso disable --provider google` is `zitadel connection remove google`: the provider is the command's argument. Any other OpenID Connect provider is `connection add oidc` (it was `--provider custom`). `zitadel auth-method password|passkey enable|disable` is now `zitadel sign-in password|passkey enable|disable`, and `zitadel idp list|get|create` is `zitadel connection list|get|create`. The old names are gone, with no aliases.
