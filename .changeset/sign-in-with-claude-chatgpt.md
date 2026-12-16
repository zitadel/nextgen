---
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/components": minor
"@zitadel/server": minor
---

Adds Sign in with Claude and Sign in with ChatGPT: `zitadel auth-method sso enable --provider claude` and `--provider chatgpt` set up the connection. When Claude or ChatGPT asks an authorization request to sign the person in with them (`idp_hint=claude`, or ChatGPT's `target_flow=chatgpt_siwc`), the flow names that provider in `step.sso_hint` and `<zitadel-login>` starts its sign-in once, without a click, so people can sign up from a Claude or ChatGPT connector. `idp_hint` may also name any connection by its slug.
