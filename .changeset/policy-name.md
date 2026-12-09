---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/config": minor
---

A policy is now named after what it configures: `password`, `sign_up` and `client_admission`.

**Breaking:** the key `operation` of a policy is now `policy`, and its values changed: `auth.factor.password.set` is `password`, `user.create` is `sign_up` and `auth.client.admit` is `client_admission`. This applies to the files under `.zitadel/policies/` and their test files, to the bodies and responses of `/policies` and `/policies/evaluate`, to the `policy` query parameter of `GET /policies` (was `operation`), to `bundle.policies` of a release build, to the handle of a release's policy pointer and to the payload of `policy.created` and `policy.updated`. The events API and an export sink get a `policy.created` or `policy.updated` event that was stored before the upgrade with `policy` too. The `policy.evaluate.denied` and `policy.evaluate.allowed` events keep `operation`. In the CLI, `policy get` and `policy test` take the policy name, `policy list` filters with `--filter policy=<name>`, and the `--json` result of `policy test` lists `policies[]`, each with `name`, in place of `operations[]` with `operation`.

**Upgrading a project:** rename `.zitadel/policies/auth.factor.password.set.json` to `password.json` and `user.create.json` to `sign_up.json` (and `auth.client.admit.json` to `client_admission.json`), rename their `.test.json` files the same way, and in each file replace `"operation": "…"` with `"policy": "<name>"`. The server migrates stored policies and releases itself.
