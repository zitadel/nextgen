---
name: zitadel-login-config
description: >-
  Change how a Zitadel project's users sign up and sign in with
  applyLoginConfig: the user schema, the login flow and its steps, password
  and sign-up policies, passkeys, identity providers such as Google, email
  verification and password reset, applications for OAuth, branding. Read
  it before the first applyLoginConfig of a task; it holds each kind's
  shape and worked changes.
---

# The login config

A project's login config is every resource sign-in is made of, as one
document, live on every primary origin of the project. `getLoginConfig` reads
it; `applyLoginConfig` changes it and it is live when the call returns;
`undoLoginConfig` goes back one change. There is no build, release or deploy
to run.

## Files in the repository come first

Before the first change, look for `zitadel.json` at the root of the user's
repository. When it is there, the login config also lives as files beside it
(in `zitadel/`, or the directory its `config` names), and the files are what
the team reviews. Then do not call `applyLoginConfig` yourself:

1. `npx @zitadel/cli doctor --json`. It changes nothing and answers one
   check per finding (`status` `ok`, `warn` or `fail`, with a `hint`): the
   files, and for each environment its secret, whether its server is up,
   the project's claim, the variables it lacks and whether it differs from
   the files. `environments` lists each one's server, project, `claim` and
   whether it is a `development` project (loopback origins only). A
   `project` warning means an unclaimed project stops within days: hand the
   user its claim link. Fix what failed, or tell the
   user what only they can (a secret, a variable's value). If a project
   differs from the files (`in_sync`), someone changed it directly: ask the
   user whether to keep that (`npx @zitadel/cli pull`) before you go on.
2. Edit the files. Each holds one resource in the shape of "The resources"
   below, named after its handle: `schemas/<objectType>.json`,
   `flows/<name>.json`, `policies/<policy>.json`, `idps/<slug>.json`,
   `applications/<slug>.json`, and `branding.json`, `oauth.json`,
   `email.json`, `authorization.json`.
3. `npx @zitadel/cli validate`, then `npx @zitadel/cli diff` and show the
   user what would change.
4. `npx @zitadel/cli apply -m "<what changed>"` once they agree. It is live
   when the command returns, and a file you deleted removes its resource
   (except `email.json`: remove email settings directly).
5. When `apply` says a file leaves out a setting the server fills in, run
   `npx @zitadel/cli pull` so the file holds it.

`zitadel.json` names the project of each environment
(`{"environments": {"staging": {"project_id": "proj_…", "url": "https://…"}}}`).
With several, `pull`, `diff` and `apply` take `--env <name>` (`doctor`
checks all without it): ask the user
which one, and apply to production only when they say so. The secret comes
from `ZITADEL_PROJECT_SECRET_<NAME>` or `ZITADEL_PROJECT_SECRET`, in the
environment or the git-ignored `.env.local`; never write it into
`zitadel.json`. `--json` answers one JSON object.

A change you apply directly while files exist is undone by the next
`apply` from the files. If you had to (the user asked, or sign-in was
broken), run `npx @zitadel/cli pull` right after and tell the user to commit
it.

Without `zitadel.json`, change the project directly as below. When the user
wants the config in their repository, write `zitadel.json` with the
project's id and URL and run `npx @zitadel/cli pull`.

Secrets stay variables either way (`setVariables`); a file holds
`${{ NAME }}` and is safe to commit. Each project needs its own values:
before the first apply to another environment, set there every variable
`doctor` reports as missing. Email settings cannot be read back:
`pull` does not write `email.json`, so write it by hand when the project
sends real mail; `apply` sends it every time.

The same files go to every environment, and a variable cannot stand in a
client's `redirect_uris` or an API's `identifier`. List every environment's
redirect URI on the client; tell the user when an API identifier would have
to differ between environments.

## How to change it directly

1. `getLoginConfig` with the project's `project_id`. Note its `version`.
2. Read each resource you change, by the `revision_id` the config lists
   (a list tool answers each resource's newest revision, which need not be
   the one live):

   | kind | handle is its | read it with | answers it under |
   | --- | --- | --- | --- |
   | `schema` | `objectType` | `listSchemas` | `schemas[].schema` |
   | `flow_definition` | `name` | `getFlowDefinition` | `flow_definition` |
   | `policy` | `policy` | `getPolicyRevision` | `config` |
   | `idp` | `slug` | `getIdpRevision` | the connection |
   | `application` | `slug` | `getApplicationRevision` | the application |
   | `branding` | (one per project) | `getBranding` | the branding |

3. `applyLoginConfig` with `project_id` and a `body` that holds
   `expected_version`, set to the `version` you read, and `set`, holding
   each changed resource whole under its kind:
   `schemas`, `flow_definitions`, `policies`, `idps`, `applications`,
   `branding`, `oauth`, `authorization`. A resource you leave out stays as
   it is live.
   `remove: [{"kind": "policy", "handle": "sign_up"}]` drops one.
4. A refusal (`rel.invalid`) lists each resource and field that failed, and
   changes nothing that serves. Fix them and apply again. A `409`
   (`rel.login_config_conflict`) means someone else changed it in between:
   read it again and reapply on top.

Resources name each other by handle: a flow names its user schema by
`objectType` in `user_schema`; a schema and a flow step name identity
providers by `slug`. The whole config is checked as one before it goes live,
so a flow that asks for a field its schema lacks is refused.

## The resources

**User schema**: what a user is made of. A JSON Schema with Zitadel's keys:
`kind: "user-schema"`, `objectType` (its handle), `metaSchema` (keep what
`listSchemas` answered), `x-identifier` (the property a user signs in with,
such as `email`), `x-auth-methods` (each of `password`, `passkey`,
`magic_link`, `otp`, `sso` with `enabled`; `sso` also lists `providers` by
slug) and `properties`. A property with `"x-unique": "project"` is unique
among the project's users. Send it without `$id` when you change the default
schema.

**Flow definition**: the steps of sign-in and sign-up. `name` (its handle),
`user_schema`, `purposes` (the step each purpose starts at: `login`,
`register`, `recovery`) and `steps`. A step has `name`, `fields` (schema
properties, or `x-auth-methods#password` for a password box), `actions`
(each `name`, `kind` such as `submit`, `passkey`, `passkey_register`,
`email_code`, `totp`, `navigate`, and a `text_key`), `transitions` (an
action's or an outcome's name to `{"target": step}` or `{"purpose":
purpose}`), optionally `on_success` (`create_user` on the step that
completes a sign-up, `set_password` on the step that ends a password
reset), `sso_providers` and `complete` on the last step (`{"name": "done",
"complete": "show"}`). Outcomes the engine fires: `user_not_found`,
`user_already_exists`, `sso_authenticated`, `sso_user_not_found`,
`totp_required`.

**Policies**, each `{"policy": name, "config": {...}}`, every setting
optional and `{}` switching every rule off:

- `password`: `min_length` (1 to 64), `max_length`, `history_depth`.
- `sign_up`: `challenge`, which proof a sign-up must bring (`zitadel_pow`
  by default). Zitadel's own sign-up protection applies either way.
- `client_admission`: `document_hosts`, the hosts whose client metadata
  documents may sign in through OAuth unregistered.
- `authentication`: `mfa_enabled`, a session proves two factor types.
- `factor_enrollment`: `first_enrollment` (`none`) and
  `factor_enrollment_link_seconds`, how long an enrollment link holds.
  Zitadel takes both policies but does not evaluate them yet.
  With `mfa_enabled: true` the apply is refused (`rel.invalid`, the fix in
  `details.details`) unless `factor_enrollment` sets `first_enrollment`,
  every schema users sign in with enables `passkey`, and each of its flows
  reaches a `passkey` action under `login` and a `passkey_register` action
  under `register`. The default login flow has neither: add them in the
  same apply.

**Identity provider** (`idps`): `slug`, `protocol: "oidc"`,
`display_name`, `template` (a logo hint such as `google`), `oidc` with
`issuer`, `client_id`, `client_secret` and `scopes`, plus `claim_mapping`
and `verified_claims` from the provider's claims to schema properties.
Secrets are variables: store them with `setVariables` (`secret: true`) and
write `${{ NAME }}` in their place. See `references/sso.md`.

**Application** (`applications`): an app that signs users in through OAuth,
`slug`, `name` and `clients`, each with `slug`, `type`, `grant_types` and
`redirect_uris`. An app that embeds `<zitadel-login>` through an SDK needs
none. Its `apis` are the APIs and MCP servers it serves, each with `slug`,
`identifier` (the URL a client sends as `resource`, which becomes the token's
`aud`; unique in the project), `kind` (`mcp` or `http`), `name` and `scopes`
(each `name` and the `description` the consent screen shows), optionally
`third_party: true` to let MCP clients and other outside clients ask for it,
`access_token_lifetime` (at most `1h`, default `5m`), `clients` (slugs of the
application's clients that serve it) and `actions` (calls Zitadel decides).
`vouch` lets the app's server sign in users the app already has
(`{"clients": ["web"], "create": "auto"}`: confidential client slugs, and
`auto` or `link_only`; see `skill://zitadel-mcp-server/SKILL.md` §6).

An agent of the app is a `confidential` client with no `redirect_uris` and
`grant_types` `client_credentials` (a token in its own name, `sub` = its
`client_id`) and `urn:ietf:params:oauth:grant-type:token-exchange` (a token
that acts for a user). Both go to the token endpoint with the client's
secret and exactly one `resource`, an API the client may ask for. For an
exchange, the app's backend hands the agent the user's access token from
its sign-in (a client of the same application), sent as `subject_token`
with `subject_token_type` `urn:ietf:params:oauth:token-type:access_token`;
`scope` may only narrow what that token holds. The agent's token carries
`act` (`{"sub": "<agent client_id>"}`) and a `delegation_id`, and ends with
the user's session or when the delegation is revoked, which also ends every
token exchanged from it.

**Email** (`email`): the provider the project's mail goes through,
`provider` (`resend` or `smtp`), `from`, and the provider's secrets as
`${{ NAME }}` references. Without it, and in every unclaimed project, mail
lands in the dev inbox (`listDevMessages`). See `references/email.md`.

**OAuth** (`oauth`): `{"enabled": true}` turns on the OAuth server.

**Authorization model** (`authorization`): `{"model": "<OpenFGA DSL 1.1>"}`,
the app's own types and relations. Read skill://zitadel-authorization/SKILL.md
before you write one: it lists what the server takes and how relations are
written and checked.

## Worked changes

Longer passwords (the recommended policy asks for 15):

```json
{"project_id": "proj_…",
 "body": {"expected_version": "rel_…", "message": "passwords of 20 or more",
  "set": {"policies": [{"policy": "password", "config": {"min_length": 20}}]}}}
```

Ask for a name at sign-up: add the property to the schema (send the whole
schema with `name` in `properties` and, if it must be given, in `required`)
and add `"name"` to `fields` of the flow's `register` step, both in one
`set`, since each is checked against the other.

Sign in with a passkey first: set `x-auth-methods.passkey.enabled` on the
schema, and give the flow's login step a `passkey` action with `"passkey":
{"target": "done"}` in its transitions; the register step a
`passkey_register` action the same way.

No sign-up: drop `register` from the flow's `purposes`, the `register`
action and transition from the login step, and the register steps
(`register`, `register-password`, `verify`). The project's users are then
only those you create with `createUser`.

A new project's flow already verifies the email after sign-up (`verify`)
and resets a forgotten password (`recover` on the password step, then
`forgot`, `totp`, `new_password`). The codes land in the dev inbox until the
project has `email`: read them with `listDevMessages` when you test sign-up.

Google or a company IdP: `references/sso.md`.

Verify emails at sign-up, reset forgotten passwords, send real mail:
`references/email.md`.

Decide what an agent or a client may do through an API: `references/decisions.md`.
