# @zitadel/config

## 0.12.0

### Minor Changes

- [`4d6a8d3`](https://github.com/zitadel/nextgen/commit/4d6a8d3ba588d743bc8b6d049fa836ea15f5c62e) - Finishes renaming identity providers to connections. `publishConnection` takes its document under `connection` instead of `idp`, and a release bundle lists connections under `connections` instead of `idps`, as does the Terraform `zitadel_release` resource. New connections get `conn_` ids, their revisions `connrev_` and identity links `connlink_`; connections created before keep their `idp_` ids. The events are `connection.created`, `connection.updated` and `connection.identity_link.created`, on entity types `connection` and `identity_link`; the scopes are `connection.read` and `connection.write`; the error codes are `conn.*`, such as `conn.not_found` and `conn.issuer_taken`, the prefix of the ids, as `app.*` is for applications. Delegations name their connection in `connection_id` instead of `idp_id`, also as the filter field, and a delegation a new revision ends is revoked with the reason `connection_revised`. Search answers a connection with the type `connection`. The connection meta-schema is `connection.json`. The CLI keeps connections in `.zitadel/connections/` instead of `.zitadel/idps/`: move an existing project's files there. A release's pointer kind stays `idp`, and `idp_hint` keeps its name, since other OAuth servers use it.

- [#4225](https://github.com/zitadel/nextgen/pull/4225) [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62) - An app can now draw its own login, in any language, and leave the rest to Zitadel. Three new calls from your server do it: `createSignIn` signs a person in with a password or a passkey, `verifySignIn` sends a further proof such as the second factor, and `createSignUp` creates the account and signs its owner in. Each answer says whether the person is signed in and what they can do next, so requiring a second factor later needs no change in your app. No stored login flow is needed. See [Sign in](https://preview.zitadel.com/docs/reference/api/sign-in).
  
  The sign-up policy has a new setting `open`: `false` refuses every sign-up, also one through a login flow or a provider such as Google. Its `challenge` also takes `turnstile`, your own Cloudflare Turnstile widget, which `createSignUp` checks with the secret key in the project's secret variable `TURNSTILE_SECRET_KEY`. A release that has both `turnstile` and a flow that signs people up is refused, because a flow cannot show the widget.
  
  When a project has no login flow and had none before, `zitadel deploy` no longer warns that its users cannot sign in. It still does for the users of a user schema that the release leaves out, because no login can sign them in.

- [#3814](https://github.com/zitadel/nextgen/pull/3814) [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da) - `POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enforced`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. A sign-in now evaluates `authentication`: with `"mfa_enforced": true` it completes only with a password and a passkey, or with a passkey that verified the user. Otherwise a login flow stays on its step with `error.unmet_authentication_requirements`, which `<zitadel-login>` shows as a text, and `createAuthAttemptHandoff` returns `409` with `att.unmet_authentication_requirements`, also for an attempt that steps up a session. Such an authentication attempt lists in `required_factors` the methods that would complete it. A sign-in follows the policy of the release it started under. A session answers an authorization request without a sign-in only when its checks meet the `authentication` policy of the release that serves the request. Otherwise the user gets the sign-in step and no code is issued, a `prompt=none` request gets `error=login_required`, the server does not end the session, and it records a `policy.evaluate.denied` event with the operation `auth.attempt.hand_off`. A token refresh and a session read do not evaluate `authentication` yet, and no enrollment evaluates `factor_enrollment`, so its settings have no effect. `POST /policies/evaluate` and `zitadel policy test` accept the `authentication` policy: a request or a case in `.zitadel/policies/authentication.test.json` names an `operation` and states the completed checks in `facts.completed_factors`, and with `"mfa_enforced": true` it is refused with the violation `mfa` unless the checks prove two factor types. A refusal for `auth.attempt.hand_off` also has the `code` `att.unmet_authentication_requirements` when the checks hold a password, a passkey or an external sign-in. With `"mfa_enforced": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.

- [#4116](https://github.com/zitadel/nextgen/pull/4116) [`b9ac9c2`](https://github.com/zitadel/nextgen/commit/b9ac9c24416b7eb5d553709099693ec4ffd9d05c) - Renames the CLI's sign-in commands. `zitadel auth-method sso enable --provider google` is now `zitadel connection add google`, and `zitadel auth-method sso disable --provider google` is `zitadel connection remove google`: the provider is the command's argument. Any other OpenID Connect provider is `connection add oidc` (it was `--provider custom`). `zitadel auth-method password|passkey enable|disable` is now `zitadel sign-in password|passkey enable|disable`, and `zitadel idp list|get|create` is `zitadel connection list|get|create`. The old names are gone, with no aliases.

- [#4126](https://github.com/zitadel/nextgen/pull/4126) [`100800e`](https://github.com/zitadel/nextgen/commit/100800e02e7d9021dff1376f8a79a8cf196b82cc) - The console, the API reference, the server's error messages and the CLI call identity providers connections throughout. The console's Connections tab lives at `/authentication?tab=connections` and a connection's page at `/authentication/connections/<id>`. The CLI's `--json` refusal reasons are `connection-*` instead of `idp-*`, and `@zitadel/config` exports `connectionConfigSchema`, `CONNECTION_DEFAULTS` and `normalizeConnectionBody` instead of their `idp` names.

- [#3827](https://github.com/zitadel/nextgen/pull/3827) [`01ddde7`](https://github.com/zitadel/nextgen/commit/01ddde7448154bbbb596dd01c9d8402d32f18d12) - The server refuses a login flow whose step offers `sso_providers` when the user schema it names does not enable `sso`, as `zitadel plan` already did.
  
  **Breaking:** In `@zitadel/config/validate`, `validateProject` no longer reports `sso/flow-enables-sso`; `validateFlowDefinition` does. Run `validateFlowDefinition` on each flow to keep the check. The id moves from `ProjectRuleId` to `FlowRuleId`.
  
  **Upgrading from an earlier version:** A flow saved that way before fails its next release build, until the schema enables `sso` or the step drops `sso_providers`.

- [#3791](https://github.com/zitadel/nextgen/pull/3791) [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4) - `zitadel setup --preset password-passkey` scaffolds a login flow that follows the password with a passkey step, where a user can use a passkey, create one or skip, and a sign-up that offers to create a passkey after the password. Users can enroll a passkey before a project requires MFA; remove the skip actions first. `<zitadel-login>` shows both steps in English, German and Italian.

- [#3713](https://github.com/zitadel/nextgen/pull/3713) [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a) - A policy is now named after what it configures: `password`, `sign_up` and `client_admission`.
  
  **Breaking:** the key `operation` of a policy is now `policy`, and its values changed: `auth.factor.password.set` is `password`, `user.create` is `sign_up` and `auth.client.admit` is `client_admission`. This applies to the files under `.zitadel/policies/` and their test files, to the bodies and responses of `/policies` and `/policies/evaluate`, to the `policy` query parameter of `GET /policies` (was `operation`), to `bundle.policies` of a release build, to the handle of a release's policy pointer and to the payload of `policy.created` and `policy.updated`. The events API and an export sink get a `policy.created` or `policy.updated` event that was stored before the upgrade with `policy` too. The `policy.evaluate.denied` and `policy.evaluate.allowed` events keep `operation`. In the CLI, `policy get` and `policy test` take the policy name, `policy list` filters with `--filter policy=<name>`, and the `--json` result of `policy test` lists `policies[]`, each with `name`, in place of `operations[]` with `operation`.
  
  **Upgrading a project:** rename `.zitadel/policies/auth.factor.password.set.json` to `password.json` and `user.create.json` to `sign_up.json` (and `auth.client.admit.json` to `client_admission.json`), rename their `.test.json` files the same way, and in each file replace `"operation": "…"` with `"policy": "<name>"`. The server migrates stored policies and releases itself.

- [#3976](https://github.com/zitadel/nextgen/pull/3976) [`4efcc3c`](https://github.com/zitadel/nextgen/commit/4efcc3cbde7084354b49175ed676bcb7f2312e3d) - A deployment can name a root account with `platform.root_user_id` (`NEXTGEN_PLATFORM_ROOT_USER_ID`): the last-resort platform admin. Every seeding makes it a platform admin, and only configuration manages it: the API deletes it, edits it or sets its password or passkeys for no one, the root account itself included, and answers `403 user.root_protected`; no sign-in flow enrolls a passkey for it. The seed and every server start fail when the id is not a user of the platform project. The hosted cloud names its bootstrap admin the root account instead of listing it in `NEXTGEN_PLATFORM_OPERATORS`, and its bootstrap document no longer puts that admin in a team. `bootstrapUserDocument` from `@zitadel/config/bootstrap-user` takes `team_id` as optional.

- [#4113](https://github.com/zitadel/nextgen/pull/4113) [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67) - Adds Sign in with Claude and Sign in with ChatGPT: `zitadel connection add claude` and `zitadel connection add chatgpt` set up the connection. When Claude or ChatGPT asks an authorization request to sign the person in with them (`idp_hint=claude`, or ChatGPT's `target_flow=chatgpt_siwc`), the flow names that provider in `step.sso_hint` and `<zitadel-login>` starts its sign-in once, without a click, so people can sign up from a Claude or ChatGPT connector. `idp_hint` may also name any connection by its slug.

### Patch Changes

- [#4046](https://github.com/zitadel/nextgen/pull/4046) [`5827104`](https://github.com/zitadel/nextgen/commit/5827104f907d2b4b46dfb0940507b820a3da7744) - With `mfa_enforced: true`, `zitadel deploy`, `deploy --dry-run`, `preview`, `release create` and `doctor` now warn about each step that ends a login flow without a passkey action, such as a "skip" button, because a user who has not used a passkey by then is refused once the policy is enforced.

- [#3962](https://github.com/zitadel/nextgen/pull/3962) [`8963496`](https://github.com/zitadel/nextgen/commit/8963496998cc826c45d6f4100eca04f5c794ea2e) - The READMEs, the configuration schema's descriptions and the console's hints name `zitadel project create` and the skills Zitadel's MCP endpoint serves where they still named `zitadel setup`.

- [#4139](https://github.com/zitadel/nextgen/pull/4139) [`e7a6f9f`](https://github.com/zitadel/nextgen/commit/e7a6f9f9b7fe9e3421806e28bcfafec65c8a9d81) - A user who already has a passkey can now add another one in a [login flow](https://preview.zitadel.com/docs/guides/edit-login-flow) only after signing in with a passkey that verified the user in that flow: a password, an external sign-in or a passkey without user verification is no longer enough. Until then the step does not offer `passkey_register`, and submitting it anyway returns the step with `error.unmet_authentication_requirements` and writes the event `auth.factor.passkey.enrollment_refused`. With `mfa_enforced: true`, a passkey registration requires user verification when the user schema does not enable `password`.

- [#4054](https://github.com/zitadel/nextgen/pull/4054) [`738293d`](https://github.com/zitadel/nextgen/commit/738293d1db20e634b8355edff4a7416fe8049b21) - In a flow from the `password-passkey` preset, `zitadel connection add` now sends a provider sign-in to the passkey step, and a new user who fills in missing fields to the step that creates a passkey. Flows that already end a provider sign-in on `done` keep their routes, and the command warns about them. See https://preview.zitadel.com/docs/guides/social-sign-in.
- Updated dependencies [[`c54f478`](https://github.com/zitadel/nextgen/commit/c54f478d5461fc7788ad07acef745f64b7cbc8c8), [`e36e817`](https://github.com/zitadel/nextgen/commit/e36e817581ce49b6bcb7d9ab6ff13554a15267e7), [`4d6a8d3`](https://github.com/zitadel/nextgen/commit/4d6a8d3ba588d743bc8b6d049fa836ea15f5c62e), [`3436717`](https://github.com/zitadel/nextgen/commit/34367179e4b3ed64da9959ef485e9ea8f544bd19), [`bb668c6`](https://github.com/zitadel/nextgen/commit/bb668c6e147a2267d01557012565cdb0905a8755), [`336688f`](https://github.com/zitadel/nextgen/commit/336688f0f678a88907aac93cb510625744ed5042), [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62), [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da), [`b9ac9c2`](https://github.com/zitadel/nextgen/commit/b9ac9c24416b7eb5d553709099693ec4ffd9d05c), [`e780be6`](https://github.com/zitadel/nextgen/commit/e780be6dcd24c6b00463c024a64918dc0fe55e84), [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426), [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783), [`5c0775b`](https://github.com/zitadel/nextgen/commit/5c0775bbeb813323d2f397e6b098eded1c1e0a27), [`2a41d17`](https://github.com/zitadel/nextgen/commit/2a41d1779104d93e411901ff957f06762bab99ca), [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8), [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67), [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b), [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a), [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63), [`4a8e2b8`](https://github.com/zitadel/nextgen/commit/4a8e2b880cab487a5cce5902029ef3b55eabfb65), [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783), [`0b9ffc5`](https://github.com/zitadel/nextgen/commit/0b9ffc5afffb3673ea771a87fd7e662bcd1134b6), [`5bada8f`](https://github.com/zitadel/nextgen/commit/5bada8fe9886bc4a70e6bd49f9c0380b2439c137), [`bc66e4d`](https://github.com/zitadel/nextgen/commit/bc66e4d81d6db23845516a3986475e429301890c), [`aa5bbd9`](https://github.com/zitadel/nextgen/commit/aa5bbd9119fe58d3d05168fe4f3cdbe8252dc447), [`4efcc3c`](https://github.com/zitadel/nextgen/commit/4efcc3cbde7084354b49175ed676bcb7f2312e3d), [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68), [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67), [`03b40ae`](https://github.com/zitadel/nextgen/commit/03b40ae22d783d15f26a149eefa471472bbed675), [`04817e8`](https://github.com/zitadel/nextgen/commit/04817e8b96c4c87eb4042205f863e2c58954a5f3), [`e47c2cc`](https://github.com/zitadel/nextgen/commit/e47c2cc117ff814875b9091d0ade1d53bd3b24be)]:
  - @zitadel/api@0.12.0

## 0.11.0

### Minor Changes

- [#3499](https://github.com/zitadel/nextgen/pull/3499) [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77) - A server can name the hosts whose OAuth clients it admits without registration: set `oauth.client_document_hosts` (`NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`), for example to `claude.ai,chatgpt.com`. A client document on any other host is never fetched, and a client whose host leaves the list is refused its next refresh. The list is the new `auth.client.admit` [policy](https://preview.zitadel.com/docs/concepts/policies), which `zitadel policy test` evaluates too.

- [#3488](https://github.com/zitadel/nextgen/pull/3488) [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade) - The platform project's OAuth issuer serves a client that presents the URL of its client ID metadata document as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do: no registration and no secret. The [consent step](https://preview.zitadel.com/docs/reference/api/flows/createFlow) shows who publishes the client's name. Set `oauth.client_documents` (`NEXTGEN_OAUTH_CLIENT_DOCUMENTS`) to `false` to admit registered clients only.
  
  **Breaking:** the authorization endpoint's error redirects now carry `iss` (RFC 9207), and the metadata advertises it: a client that compares the whole redirect URL must accept the parameter.

- [#3494](https://github.com/zitadel/nextgen/pull/3494) [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802) - A sign-in now answers an OAuth authorization request: [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow) with `auth_request_id` ends in a redirect to the client with its code, and asks the person for consent first when the client is not the project's own. `<zitadel-login>` reads the request from the page's `auth_request` parameter and renders the consent step with the new `<zl-consent>` atom, which the built-in and the ejectable templates place; a template that leaves it out gets it back before its first button. The person chooses which scopes to grant: reading starts ticked, every change and delete takes a deliberate tick, and the client gets a token for the chosen scopes only. The scopes are in a section per access (view, create and change, delete), each closed to one line: a checkbox that grants all of it, how many of its scopes are granted, and a button that opens them. A login UI of your own names the grant in the `accept` submission's `fields.scopes`; when the request asks for an API's scopes, an accept that grants none of them, or leaves `fields.scopes` out, is refused with `400 flow.consent_scopes_invalid`. Word your API's scopes in your app's `locales` (`consent.scope.<scope>`).
  
  **Breaking:** a flow definition can no longer name a step `consent` or `account_choice`: the server inserts those steps itself, and the server, the meta-schema and the config validator refuse a definition that uses either name, so rename the step. `createFlow` now refuses an `auth_request_id` unless the browser holds the cookie the authorization endpoint set for that request and sends the request from the issuer's origin; it answers `400` with the new error code `flow.auth_request_invalid`.

- [#3473](https://github.com/zitadel/nextgen/pull/3473) [`589027c`](https://github.com/zitadel/nextgen/commit/589027c170cdc277b18a9f9acb72d6176570b4a1) - The `.zitadel/schemas/README.md` that `zitadel setup` writes lists how each user schema property shows in the login component, including must-accept checkboxes and the types the login can't collect yet. See [Edit the login flow](https://preview.zitadel.com/docs/guides/edit-login-flow).

### Patch Changes

- [#3469](https://github.com/zitadel/nextgen/pull/3469) [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49) - `<zitadel-login>` marks a checkbox the user schema pins to `const: true`, such as accepting terms, with the required asterisk and blocks the step until it is ticked. The flow API now returns that rule as `validation.const` on the field.
- Updated dependencies [[`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`c7a1464`](https://github.com/zitadel/nextgen/commit/c7a14645bda95407cde681a05495dd6f06b66c46), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`019709f`](https://github.com/zitadel/nextgen/commit/019709fd90e1cfe8d51ebde3573985c8c57afa27), [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77), [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade), [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805), [`b53ae42`](https://github.com/zitadel/nextgen/commit/b53ae42692160c55de0206b39dfe3f4dde4242de), [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`a969077`](https://github.com/zitadel/nextgen/commit/a969077fb9a5551c32f14e2fb028d422717604ec), [`348f144`](https://github.com/zitadel/nextgen/commit/348f1445634d18785ee025ee801fc326dcd8aece), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3)]:
  - @zitadel/api@0.11.0

## 0.10.0

### Minor Changes

- [#3378](https://github.com/zitadel/nextgen/pull/3378) [`074a400`](https://github.com/zitadel/nextgen/commit/074a400c74c8929a5b3359fab0fb827c7ed2a8b6) - `zitadel settings oauth enable` turns the project's OAuth authorization server on: it writes `.zitadel/oauth/oauth.json`, the one settings file beside the branding descriptor, and `zitadel deploy` ships it as the release's `oauth` resource. A release without the file leaves the authorization server off. `@zitadel/config` exports the file's `oauthConfigSchema`, its `oauth-settings.json` meta-schema and `OAUTH_FILE_SCHEMA_REF`, and the OpenAPI description of the OAuth settings names the file.

- [#3201](https://github.com/zitadel/nextgen/pull/3201) [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8) - A release can declare applications: `POST /releases/build` takes `applications`, served by the deployments of that release ([docs](https://preview.zitadel.com/docs/reference/api/releases/buildRelease)), and a deploy is refused while a declared client's `${{ NAME }}` secret variable has no value, holds a plain value, or holds a secret that is empty or not a string. `GET /applications/revisions/{revision_id}` reads what a release pins, and the console's release detail lists the applications and OAuth settings it pins.
  
  `zitadel deploy` sends the applications under `.zitadel/applications/<slug>.json` with the release, and `deploy --dry-run` shows an added, changed or removed application in its diff. Before anything is uploaded, a deploy refuses a file that breaks the application schema, a client without a `client_id`, a confidential client that does not name its secret as a `${{ NAME }}` variable, two files with one slug, two clients with one `client_id`, and a secret variable another client or a connection names, and it refuses a secret variable the project lacks or holds as a plain value. `setup` copies the schema to `.zitadel/meta/application.json`, so editors check the file's shape. `@zitadel/config` exports `applicationConfigSchema` and `declaredApplicationIssues`.

- [#3386](https://github.com/zitadel/nextgen/pull/3386) [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89) - `<zitadel-login>` now loads only what a page uses: the template engine, the HTML sanitiser and the German or Italian texts load when a page first needs them, so every SDK's app stays under the bundlers' 500 kB chunk warning. `standalone.mjs` is now minified. `@zitadel/config/template-tags` holds the template tag names without the validator.
  
  **Breaking:** `de`, `it` and `builtinLocales` are no longer exported from the package root or `@zitadel/components/orchestrator`. Import them from `@zitadel/components/locales`; the widget still picks the translation for the page's language by itself.

### Patch Changes

- Updated dependencies [[`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b), [`938e678`](https://github.com/zitadel/nextgen/commit/938e6787b788e8a61dae7b88ffde01f6e7a57cc1), [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb)]:
  - @zitadel/api@0.10.0

## 0.9.0

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.9.0

## 0.8.0

### Minor Changes

- [#3076](https://github.com/zitadel/nextgen/pull/3076) [`a242dac`](https://github.com/zitadel/nextgen/commit/a242dacc9badeac3a451b89d2c6ef1e81031ccbf) - `@zitadel/config` exports `webApplication()`, which builds an application document for a web app: one confidential OAuth client that signs users in with the authorization code grant and returns them to the redirect URIs you pass. `APPLICATION_PRESETS` lists the preset names. Both are also exported from `@zitadel/config/application-presets`, which runs in the browser.

### Patch Changes

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - `zitadel api` reads its JSON body from `--file <path>` (or `--file -` for stdin), matching the body flag on the create and update commands and freeing `--input` for a whole invocation as JSON. The flows README that ships into customer projects names the new flag.
  
  **Breaking:** `api --input <path>` is now `api --file <path>`.

- [#3179](https://github.com/zitadel/nextgen/pull/3179) [`224b845`](https://github.com/zitadel/nextgen/commit/224b8451c3ebd7ffa9c37eccf25e0d47cb9453d8) - A branding `typography.font_url` without a `typography.font_family` is now refused with the spec's own wording, "font_family is required when font_url is present", reported at `typography.font_family`. The rule is generated from the spec's `dependentRequired` instead of repeated by hand.
- Updated dependencies [[`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c), [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d), [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1)]:
  - @zitadel/api@0.8.0

## 0.7.0

### Minor Changes

- [#2943](https://github.com/zitadel/nextgen/pull/2943) [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd) - Flow definitions no longer take a `status`: every flow a release pins is served, and the release alone decides which flows are live.
  
  **Breaking:** a flow definition that still sends `status` is refused. Delete the `"status"` line from each file in `.zitadel/flows/` before the next `zitadel deploy`. A `draft` flow is served as soon as a release pins it, including a release deployed before the upgrade, so move a draft out of `.zitadel/flows/` and deploy before upgrading if it should stay off.

- [#2839](https://github.com/zitadel/nextgen/pull/2839) [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce) - `zitadel setup` now writes the sign-up policy, `.zitadel/policies/user.create.json`, beside the password policy. It names the challenge every password or passkey sign-up solves, Zitadel's built-in proof of work, which applies with or without the file. Deploy it like any [policy](https://preview.zitadel.com/docs/guides/deploy#policies); `POST /policies` and `zitadel policy test` take `user.create` too.

### Patch Changes

- [#3067](https://github.com/zitadel/nextgen/pull/3067) [`0c5c523`](https://github.com/zitadel/nextgen/commit/0c5c523d267b61b631f047ec4e29d8c0278ef462) - The branding README that `zitadel branding eject` writes into `.zitadel/branding/` now explains a logo per light and dark theme under `theme`, and that the component's `theme` attribute wins over `theme.mode`. It also says that a login already open keeps the release it started with, and that image URLs may use `http://` on loopback hosts while you develop.

- [#2379](https://github.com/zitadel/nextgen/pull/2379) [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd) - `zitadel variable list`, `origin list`, `env list` and `resources` answer an empty result with `No <things> found.`, like every other list. A blank display name, client id or client secret is reported as empty rather than as an instruction to type one; it reaches `--json` only as an error `message`.

- [#3109](https://github.com/zitadel/nextgen/pull/3109) [`80fc7e8`](https://github.com/zitadel/nextgen/commit/80fc7e8855d10e0127875c67bea19754864b4b79) - Every `zitadel` resource command names its resource in the singular, as
  `zitadel release`, `zitadel deployment` and `zitadel variable` already did:
  `zitadel user list`, `zitadel policy test`
  ([CLI reference](https://preview.zitadel.com/docs/reference/cli)). The plural
  of every noun still runs the same command, so `zitadel users list` keeps
  working; help, completion and the reference show only the singular.
  
  **Breaking:** nothing you type stops running, but what the CLI prints names
  the singular whichever spelling you typed. With `--json`, the envelope's
  `command` is `user:list` where it was `users:list`, and the `topic` that
  `zitadel resources` and a `--dry-run` report is `user`, for `users`, `teams`,
  `sessions`, `events`, `grants`, `idps`, `projects`, `schemas`, `policies` and
  `flow-definitions` alike. `zitadel commands` lists the singular ids only. A
  script that compares one of those values needs the new name. A plural typed
  alone, such as `zitadel users`, no longer prints that topic's help: it fails
  as an unknown command and names `zitadel user --help` as its next command.

- [#3150](https://github.com/zitadel/nextgen/pull/3150) [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0) - Update dependencies to their latest minor and patch releases.

- [#3152](https://github.com/zitadel/nextgen/pull/3152) [`9ffa302`](https://github.com/zitadel/nextgen/commit/9ffa302ac7c5b063fe1abe061ebd0ffba1c72728) - The flows README that `zitadel setup` writes into `.zitadel/flows/` now explains how to let a user who forgot their password back in: set a new one with `zitadel api setUserPassword`, since a flow can't offer a recovery step yet.

- [#2643](https://github.com/zitadel/nextgen/pull/2643) [`9379df0`](https://github.com/zitadel/nextgen/commit/9379df0c077481ac9eecaa24d292239241422355) - The `.zitadel/policies/README.md` that `zitadel setup` writes no longer says a user can change their own password: `history_depth` is checked only then, which no sign-up or API call does yet. It also shows `max_length`'s lower bound as `min_length`, links the NIST guidance, and links the new guide, [Set the password policy](https://preview.zitadel.com/docs/guides/password-policy).
- Updated dependencies [[`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4), [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259), [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1), [`0860713`](https://github.com/zitadel/nextgen/commit/086071351ac81424f2b53e810d1173dd8389cd9e), [`3d6fba7`](https://github.com/zitadel/nextgen/commit/3d6fba7485989700f730319527f494899df6ab1a), [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7), [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd), [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32), [`15afc63`](https://github.com/zitadel/nextgen/commit/15afc6395b3f0f07a0578a2235c32c371fdfd5ab), [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4), [`06d55b4`](https://github.com/zitadel/nextgen/commit/06d55b49e70b3193da5cc2bb668134772707488e), [`7d1dfa6`](https://github.com/zitadel/nextgen/commit/7d1dfa61b17b31c576eeb114eadd9bcb1662e696), [`8bac5fd`](https://github.com/zitadel/nextgen/commit/8bac5fde36160591dbff98e8d79be4d030484469), [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce)]:
  - @zitadel/api@0.7.0

## 0.6.0

### Minor Changes

- [#2888](https://github.com/zitadel/nextgen/pull/2888) [`8f2033e`](https://github.com/zitadel/nextgen/commit/8f2033e8404f2eddbf77fd4438fdb8a5421ca950) - `POST /applications` registers an application with its OAuth clients, or revises one by slug, and `GET /applications/{id}` reads it ([docs](https://preview.zitadel.com/docs/reference/api/applications)). Both return not implemented until the server implements them.

- [#2889](https://github.com/zitadel/nextgen/pull/2889) [`4860117`](https://github.com/zitadel/nextgen/commit/486011736d8891f7527ae684b15b6b295fa8ad38) - Every command now reads, checks and writes `.zitadel/` through one configuration library, so they all hold the files to the same rules and refuse with the same errors. `@zitadel/config` adds `referencedClientIdVariable` and `referencedClientSecretVariable`, which read a credential reference as the variable it names.
  
  **Breaking:** `deploy`, `preview` and `release create` refuse an invalid configuration with one `E_VALIDATION`, "Configuration validation failed (N issues)", whose `details.issues` lists `{rule, path, steps?, message}`; the separate "Flow validation failed", "SSO configuration is not consistent" and "Missing environment variables" errors and the `handle` and `step` fields are gone, a missing variable is an `environment/missing-variable` issue for each file that references it, and warnings name the file. `setup` writes the configuration and publishes it in its first deploy instead of creating each resource on its own. When that deploy is refused, `setup` still succeeds, keeps the project and files, and suggests `deploy`. The `auth-method` commands refuse when any file under `.zitadel/` does not parse, fails its contract or fails the per-file checks `deploy` makes (a literal `client_secret`, a branding template or `$file` that cannot be read, an unknown connection field, endpoint problems), even a file the command does not change, and refuse to write or remove a file whose path resolves outside `.zitadel/`, through a symlink for one. `auth-method` results report `notices` instead of `kept` and `untouched`. New `.zitadel/state.json` files have no `resources` section, so an older CLI fails on them. `setup`, `branding eject` and `doctor --fix` never replace a `.zitadel/meta/` schema when the project pins a newer `@zitadel/*` package. `doctor`'s schema check validates every file under `.zitadel/`. `auth-method sso enable` now keeps a provider route it did not write and says so, instead of resetting it. `deploy` no longer only warns when a release would leave existing users unable to sign in: it asks first, and a non-interactive run, `deploy --dry-run` included, refuses with `E_CONFIRMATION_REQUIRED` unless it is given the new `--force`. A lockout check that could not finish still only warns. Deploy's lockout check no longer follows a transition into another flow, and a literal `client_secret` is refused by the `connection/literal-secret` rule. `deploy` also refuses a schema or flow step that lists the same provider twice (`sso/duplicate-provider`), a connection with a field its contract does not know (`sso/unknown-connection-field`) and a claim name with surrounding whitespace (`sso/claim-name-whitespace`). It warns about a claim whose scope the connection does not request (`sso/claim-needs-scope`), a claim mapped to a property of another type (`sso/claim-type-mismatch`), a verification source that is not a boolean claim (`sso/verification-source-not-boolean`) and a subject claim that can change (`sso/subject-claim-unstable`).
  
  `doctor`'s schema check may list the project's connections on the server, using `zitadel.json` and `.zitadel/secret`, when `sso/subject-claim-unstable` could apply; it and `deploy` leave that warning out when the listing cannot be read, and `doctor` checks no environment, so `environment/missing-variable` is `deploy`'s alone. A flow is matched to a local schema by `objectType`, `$id`, the id in `.zitadel/state.json` or the file name at the end of its `user_schema` URL, so flow and SSO rules can apply where they did not. `pull` refuses before it writes anything for an unsafe handle, two broken files holding one handle or two pinned handles resolving to one file. `setup --dev-port` lists providers by connection slug and stops when `.zitadel/idps` cannot be read, and `policies test` reports an invalid policy file in `details.issues`. A file under `.zitadel/` that cannot be written because a directory it needs is a file is refused with `<path> cannot be written (ENOTDIR)` and a hint to remove that file. A directory where a file is to be removed is refused with `<path> cannot be removed (EISDIR)`. A file under `.zitadel/` that is not valid JSON is refused with its path and the line and column of the error, such as `.zitadel/branding/branding.json: cannot be parsed: invalid JSON at line 5, column 18`, and never with a piece of the file.

- [#2687](https://github.com/zitadel/nextgen/pull/2687) [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b) - User attributes must now match their schema's `format`. Creating a user, patching one and signing up all refuse a value like `not-an-email` for a `format: email` property, with `attributes_invalid` naming the attribute, so `zitadel users create` and `users update` do too. This covers the standard JSON Schema formats, such as `email`, `uri`, `uuid`, `date` and `date-time`. Any other format, such as `phone`, stays a label.
  
  **Breaking:** values stored before this change get no exception. A patch to a user holding a value that fails its `format` is refused until the same request corrects it, and a stored identifier that fails its `format` no longer signs in or starts recovery. Correct such values through `PATCH /users/{id}` or `zitadel users update`.
  
  In a login flow, a blank optional field with a format counts as unset, and a `date-time` field gets a date and time input.
  
  A `--user-file` document that creates a user with a bad value now stops the server from starting.

### Patch Changes

- [#2905](https://github.com/zitadel/nextgen/pull/2905) [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e) - A value the API spec refuses by pattern (an ID, a slug, a URL, a colour or a font stack) is now refused in plain words that say what a valid value looks like, in place of a raw regex.

- [#2905](https://github.com/zitadel/nextgen/pull/2905) [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e) - `deploy` now says each refused branding value once, at its own field and in plain words (a font URL, a font stack, a logo URL or a palette colour), instead of a raw regex or a `(root)` finding, and still says so when another field in the file is also wrong.

- [#2919](https://github.com/zitadel/nextgen/pull/2919) [`d2409a3`](https://github.com/zitadel/nextgen/commit/d2409a323308123f9881b752ffc292d7a475bad6) - `setup` now asks for the sign-in button's name before the connection's name, and suggests the connection's name from it: "Zitadel Cloud" offers `zitadel-cloud`, which the developer accepts or edits. A typed or flagged slug is still used as given.

- [#2726](https://github.com/zitadel/nextgen/pull/2726) [`e741248`](https://github.com/zitadel/nextgen/commit/e741248d1f4447ecda85c05395d209a011946bed) - On a user schema's root or a property, a key JSON Schema does not define, such as a misspelt `minimumLength`, or an `x-` key Zitadel does not define, is now refused instead of silently constraining nothing. `zitadel deploy --dry-run` and `zitadel doctor` report it before upload, naming the schema, the property and the key.
- Updated dependencies [[`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1), [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94), [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401), [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824)]:
  - @zitadel/api@0.6.0

## 0.5.0

### Minor Changes

- [#2533](https://github.com/zitadel/nextgen/pull/2533) [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db) - A login flow now chooses whether `<zitadel-login>` switches between sign-in and sign-up on its own, except on a step offering a provider that creates users, and `{ "purpose": "register" }` alone moves to another purpose. `zitadel deploy --dry-run` warns about a switch left out ([flows and schemas](https://preview.zitadel.com/docs/concepts/flows-and-schemas)).
  
  **Breaking:** a flow definition read back through the API (`GET` and list) leaves out a transition's `target` when the transition only names a `purpose`, and a client generated from an earlier API spec fails to read it because it requires `target`. Upgrade `@zitadel/api`, or regenerate your client from the new spec, before deploying a flow that uses the short form. A transition's `target` may no longer be `""`: leave it out instead.

- [#2493](https://github.com/zitadel/nextgen/pull/2493) [`bbc6bc5`](https://github.com/zitadel/nextgen/commit/bbc6bc54255991e59d949553c95fe8ded17a7bd4) - Add the Node-only `@zitadel/config/bootstrap-user` export so setup tools can generate bootstrap user documents using the same password hashing and document format as `zitadel start`.

### Patch Changes

- [#2752](https://github.com/zitadel/nextgen/pull/2752) [`6777ed8`](https://github.com/zitadel/nextgen/commit/6777ed8c876124123732efc9f7887c2e5a056c63) - `zitadel auth-method password|passkey|sso disable --dry-run` now refuses to remove a schema's last way to sign in without `--force`, as the real run does, and `zitadel deploy` warns when a login flow can finish without verifying a password, passkey or SSO sign-in.

- [#2757](https://github.com/zitadel/nextgen/pull/2757) [`2e14564`](https://github.com/zitadel/nextgen/commit/2e145640554b0a4ec4de20a7a02f47c01c1d1d90) - `zitadel deploy --dry-run` and `zitadel doctor` now refuse a user schema whose `x-auth-methods` holds a key that is not an authentication method, such as a misspelt `pasword`, and suggest the method it was likely meant to be. An unknown key inside a method and an empty `x-auth-methods` are refused too. Before, the dry run passed and the deploy failed with a generic request error.

- [#2675](https://github.com/zitadel/nextgen/pull/2675) [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560) - `<zitadel-login>`'s error for an unknown `flow-name`, the `@zitadel/components` and `@zitadel/config` READMEs and the branding API reference now name `zitadel deploy` instead of the removed `zitadel apply` and `zitadel plan`.

- [#2597](https://github.com/zitadel/nextgen/pull/2597) [`9b687fe`](https://github.com/zitadel/nextgen/commit/9b687fe88342b80349bea5fecfdce94044fa1799) - `zitadel deploy` now prints which schema or flow the server rejected and why, instead of only `release: invalid`. A schema that fails the meta-schema names the failing property path and keyword. The `warn/password-without-identifier` warning no longer fires for a password step reached through an SSO email collision, so the scaffolded flow deploys without a false `sso-conflict` warning.

- [#2682](https://github.com/zitadel/nextgen/pull/2682) [`14d27d8`](https://github.com/zitadel/nextgen/commit/14d27d8ede0f092b9a7f2c09b374637cbcbb33e7) - The `.zitadel/flows/README.md` that `zitadel setup` writes now lists its edits by goal, each with the JSON to change, and says that a required schema property must be collected by a step. The docs add [Edit the login flow](https://preview.zitadel.com/docs/guides/edit-login-flow).

- [#2824](https://github.com/zitadel/nextgen/pull/2824) [`db8ecc2`](https://github.com/zitadel/nextgen/commit/db8ecc2e5192d43e5042590462eeb7bbde544e31) - `zitadel policies test --help` now says that test cases go in `<operation>.test.json` beside the policy, not on the command line, and that the server evaluates them; the policies README that `setup` writes says that a policy applies once a deployed release carries it, for passwords set through the API too, that a pull request's `preview` applies it only on that pull request's preview URLs, and that a history case needs `history_depth` 2 or more.

- [#2693](https://github.com/zitadel/nextgen/pull/2693) [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede) - Update dependencies that have published security advisories. `@zitadel/cli` now
  requires `undici` 7.30.1 or later, which fixes TLS certificate validation being
  skipped, cache poisoning across redirects and several denial-of-service bugs.
  `@zitadel/cli`, `@zitadel/api` and `@zitadel/config` require `zod` 4.6.6 or
  later, which stops oversized collections from exhausting memory during
  validation. The console embedded in the server picks up the `seroval` and `zod`
  fixes.

- [#2756](https://github.com/zitadel/nextgen/pull/2756) [`aa65acf`](https://github.com/zitadel/nextgen/commit/aa65acf7a7f7e8ab7f5d319592d20479e1adb0e7) - The `.zitadel/schemas/README.md` and `.zitadel/flows/README.md` that `zitadel setup` writes now name the `zitadel auth-method password|passkey` commands and show how a flow step offers each method. The docs add [Turn password and passkey sign-in on and off](https://preview.zitadel.com/docs/guides/sign-in-methods).
- Updated dependencies [[`1332c85`](https://github.com/zitadel/nextgen/commit/1332c85f4211617f19e1d49e02fa5f7c02e7223c), [`7f2568d`](https://github.com/zitadel/nextgen/commit/7f2568d166800273f7aaa42a3e5a2c6fcb5d5cf0), [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b), [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6), [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99), [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a), [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db), [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede)]:
  - @zitadel/api@0.5.0

## 0.4.0

### Minor Changes

- [#2527](https://github.com/zitadel/nextgen/pull/2527) [`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924) - Every paged list method of the [`@zitadel/api` client](https://preview.zitadel.com/docs/sdks/api-client) now has `items()`, `pages()` and `all()`, which follow the cursor for you, and `createZitadelClient` takes `onResponse` and `onError` hooks; `@zitadel/api/client` exports `pagedFunctions`, each paged function's typed readers of a page's items and cursor and the arguments of its next page. The CLI no longer stops `--all`, the resource list commands or `zitadel api --paginate` when a server sends the same page cursor twice: that is a server bug, and the client trusts the paging contract. `deploy`, `preview`, `release create` and `setup`'s first deploy check the release body against the API's own schema before sending it, and name each field it refuses. `@zitadel/testing` no longer re-checks the ids the server answers its bootstrap and seeding with, and types `BootstrappedProject.previewSecret` as always present, as the server always issues one. `@zitadel/config`'s `getDefaultHumanUserSchema` is typed as the user schema document it returns, `$id` included, and exports that type as `UserSchemaDocument`; `getDefaultHumanUserSchemaBody` returns it without `$id`, as an inline schema in a release bundle must be.

### Patch Changes

- Updated dependencies [[`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924), [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954), [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a), [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10), [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b), [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15), [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da)]:
  - @zitadel/api@0.4.0

## 0.3.0

### Minor Changes

- [#2353](https://github.com/zitadel/nextgen/pull/2353) [`1f44571`](https://github.com/zitadel/nextgen/commit/1f445718ef34b78571a5b970665d7556eea79894) - `zitadel policies test` runs the cases in `.zitadel/policies/<operation>.test.json` against your policy. Each case gives the operation's input (for the password policy, the password itself), optionally the facts the operation would look up (`self_service`, `history_matches`), and the decision it expects: `allowed`, and optionally the error `code` and exactly the `violations`. Zitadel evaluates every case as a real password set would, so a case also covers how the password is counted. By default the cases run against the policy file beside them; `--release <id>` runs them against the policy a built release pins, before you deploy it. A failing case fails the command with `E_VALIDATION` and lists what was expected and what Zitadel decided. `deploy` never carries test files, editors validate them against the new `.zitadel/meta/policy-test.json`, and the policies README that `setup` writes shows an example.

### Patch Changes

- [#2417](https://github.com/zitadel/nextgen/pull/2417) [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15) - `<zitadel-login>` now shows the project's minimum password length under the password field while someone chooses a password, instead of only after a too-short submit. The designs `zitadel branding eject` copies show it too; a template you ejected earlier gets it by adding `| fieldRuleHint: f` to its `field_help` line. A field's clear button no longer appears while the field is empty.
- Updated dependencies [[`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3)]:
  - @zitadel/api@0.3.0

## 0.2.0

### Minor Changes

- [#2270](https://github.com/zitadel/nextgen/pull/2270) [`08a369b`](https://github.com/zitadel/nextgen/commit/08a369b1b6e2218f284df5950bf65e5249091ea0) - `zitadel deploy` now carries operation policies from `.zitadel/policies/`, one file per operation, checked against the new `.zitadel/meta/policy.json` schema before anything is sent; `zitadel policies list` and `policies get` read them back ([docs](https://preview.zitadel.com/docs/reference/cli/policies/list)). Sign-ins and sign-ups use the policy the deployed release carries, so deploying without a file switches that policy off.

- [#1803](https://github.com/zitadel/nextgen/pull/1803) [`b8fb271`](https://github.com/zitadel/nextgen/commit/b8fb271bacc623010daedf8d2b019fba5b374171) - Rework the console navigation: logo and collapse toggle in the sidebar, project and team switchers and a ⌘K search in the top bar, an account menu with theme and sign-out, and one title line per screen. Settings is your profile, with your passkeys and linked accounts, and teams gain Overview and Members tabs. `@zitadel/config/server` exports `DEFAULT_SERVER`, the CLI's default server.

- [#2231](https://github.com/zitadel/nextgen/pull/2231) [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5) - The password step of `<zitadel-login>` shows the account as a full-width chip that goes back to use another account, with an avatar generated from the typed identifier, so it never confirms an account exists; the console shows the same avatar. Custom templates get the chip as `<zl-account>`, and `<zl-avatar>` and `@zitadel/components/avatar` export the avatar for your own pages.

- [#2279](https://github.com/zitadel/nextgen/pull/2279) [`65e1b78`](https://github.com/zitadel/nextgen/commit/65e1b7834326cfdd82e366df33df026769bf07af) - `zitadel setup` now writes and publishes a password policy for every new project, `.zitadel/policies/auth.factor.password.set.json`, with a minimum of 15 characters, NIST's minimum without a second factor, and a README on its settings. The wizard offers 15, 8 or none; `--password-min-length <n>` sets another, `0` none. Change it in the file and publish it with `zitadel deploy`.
  
  **Breaking:** a scripted `zitadel setup` now publishes a 15-character minimum. If your scripts or tests register users with passwords shorter than 15 characters, use longer ones, or pass `--password-min-length` with the length you need.

### Patch Changes

- [#2368](https://github.com/zitadel/nextgen/pull/2368) [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9) - `zitadel setup --use-case consumer` and `--use-case business` now make a user's given and family name their display name (`x-display`), so a signed-in session reads "Ada Lovelace" instead of only the email, in `getSession()` and `<zitadel-session>`.
  
  **Upgrading a project set up earlier:** add `"x-display": ["givenName", "familyName"]` to its user schema and run `zitadel deploy`; users who sign up after that show their name.

- [#2373](https://github.com/zitadel/nextgen/pull/2373) [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19) - `<zitadel-login>` now says why it switched between sign-in and sign-up by itself: an email without an account becomes a sign-up, with a note to fix a typo in the email field, and one with an account a sign-in; an identity provider sign-in without an account gets the same note. Flow API steps carry `purpose` and, after a switch, `notice`.
  
  **Upgrading a page or design from an earlier release:** a page that shows its own heading in place of the widget's should follow `step.purpose` from the `zitadel-flow-step` event, not step names, and a design ejected earlier shows the notice once its template renders `messages`, as the designs `zitadel branding eject` copies now do.

- [#2328](https://github.com/zitadel/nextgen/pull/2328) [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1) - The packages no longer ship `.d.ts.map` files. They pointed at `src` files the packages do not publish, so an editor's go-to-definition already landed on the `.d.ts`; it still does.
- Updated dependencies [[`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341), [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87), [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8), [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d), [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19), [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd), [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3), [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f), [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02), [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3)]:
  - @zitadel/api@0.2.0

## 0.1.0

### Patch Changes

- [#2155](https://github.com/zitadel/nextgen/pull/2155) [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1) Thanks [@fforootd](https://github.com/fforootd)! - The password step of `<zitadel-login>` now shows the account it signs in to, with a "Use another account" link that goes back to the step where the email was typed. Templates ejected with `zitadel branding eject` before this release keep their markup; eject again to get the account row.

- [#2155](https://github.com/zitadel/nextgen/pull/2155) [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1) Thanks [@fforootd](https://github.com/fforootd)! - `<zitadel-login>` shows a spinner only on the button that was used: following the "Sign up" or "Sign in" link no longer spins the "Continue" button, and a secondary button such as "Use a passkey" now shows its own progress.
- Updated dependencies [[`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f), [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b), [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b), [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374), [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557), [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030)]:
  - @zitadel/api@0.1.0

## 1.0.0-alpha.28

### Patch Changes

- [#2056](https://github.com/zitadel/nextgen/pull/2056) [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf) Thanks [@fforootd](https://github.com/fforootd)! - Built-in schemas are now named under `https://zitadel.com/schemas/v1`, for example `https://zitadel.com/schemas/v1/user-schema.json`, instead of `https://nextgen.com/api/schemas`, a domain Zitadel does not own. The base is an identifier, not an address: the server never fetches a URL in either namespace. Existing projects need no change: a built-in schema's id resolves under either base everywhere the API reads one, including `GET /schemas/{id}`, a flow definition's `user_schema`, a release's schema pointer, the users list's `schema` filter, and bootstrap user documents. A server still configured with the previous base accepts the new ids too. Projects created by `zitadel setup` from now on reference the new URLs, so pair this CLI with a server from this release or later.

- [#2153](https://github.com/zitadel/nextgen/pull/2153) [`21ac783`](https://github.com/zitadel/nextgen/commit/21ac783d40f0480d93aaea550eb938e8f98a96dd) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel plan` shows an edit inside a list as the lines that changed. A flow's
  steps and a step's actions are matched by `name`, so adding a field to one step
  prints that one line under the step, with the untouched steps summarized as
  hidden, instead of the whole `steps` list removed and added again. Lists of
  values such as `fields` mark the items added or removed.

  `zitadel apply` and `zitadel setup` no longer rewrite your `.zitadel/` files
  with what the server stored: after applying a connection, `.zitadel/idps/*.json`
  no longer gains `pkce_enabled`, `token_endpoint_auth_method` and
  `id_token_mapping`. A field you leave out reads as the server's default, so
  `plan` reports no change after an `apply`. The one file `apply` still rewrites,
  and lists in `files_updated`, is a flow whose `user_schema` pins a schema
  revision id the apply superseded.

- [#2151](https://github.com/zitadel/nextgen/pull/2151) [`b53ef49`](https://github.com/zitadel/nextgen/commit/b53ef494bce234fc3f1e54c6cb4bd0cf288423c5) Thanks [@fforootd](https://github.com/fforootd)! - Editors no longer flag `zitadel.json` for an unreachable schema. `zitadel setup` now writes the schema of `zitadel.json` to `.zitadel/meta/project.json`, next to the flow and user-schema dialects, and points the file's `$schema` at it, so editors validate the project configuration offline instead of trying to load `https://schemas.zitadel.com/v2/project.schema.json`, which never existed. In a project set up earlier, delete the `$schema` line from `zitadel.json` to silence the warning; only editors read it.

- Updated dependencies [[`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab), [`628e101`](https://github.com/zitadel/nextgen/commit/628e101e5c254ab8bdaca830fc6e4acbd084b41e), [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f), [`f65cebe`](https://github.com/zitadel/nextgen/commit/f65cebe8142daaab33882a8ae22822a75bd94e6f), [`e90dade`](https://github.com/zitadel/nextgen/commit/e90dade940d52ce4827ed63d0171d0de68cf2959)]:
  - @zitadel/api@1.0.0-alpha.28

## 1.0.0-alpha.27

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#1698](https://github.com/zitadel/nextgen/pull/1698) [`c98df9c`](https://github.com/zitadel/nextgen/commit/c98df9c779cac941333ad7a6b361fcbde04cca7e) Thanks [@mridang](https://github.com/mridang)! - Add a custom OpenID Connect provider to the CLI. `zitadel sso enable --provider custom` takes a connection name (`--slug`), a sign-in button name (`--display-name`), an `--issuer` and optional `--scopes` (`openid` required, defaulting to `openid profile email`), and writes `.zitadel/idps/<slug>.json`, enables it on the user schema and adds it to every login flow, as it does for Google. The connection is identified by its slug rather than its issuer, so a Project can hold several connections to one issuer; a name already used for a connection to a different issuer is refused. `zitadel setup` offers the same as "another OpenID Connect provider", with `--sso custom` and `--sso-slug`, `--sso-display-name`, `--sso-issuer` and `--sso-scopes` for scripted runs. The connection maps the standard OpenID Connect claims the schema defines and trusts `email` only when the provider reports `email_verified`; other mappings are made by editing the file. Adding a second provider after `apply` no longer reports the conflict and registration steps as hand-edited because the platform filled in their empty `gates` and `sso_providers`. `@zitadel/config/idp` no longer exports `ISSUER_REQUIREMENT` or `isSupportedIssuer`; use `parseIssuer`, which returns the issuer or why it is refused. `idpProvider` and `IDP_PROVIDERS` now cover only the catalog's own providers, `IdpProvider.template` is `string | undefined` because a custom connection names no template, and `selectionSlug` is gone in favour of `providerOf(selection).slug`.

- [#1703](https://github.com/zitadel/nextgen/pull/1703) [`3f55e42`](https://github.com/zitadel/nextgen/commit/3f55e42ec5a86f2a335b39639414faa2864e292c) Thanks [@mridang](https://github.com/mridang)! - `zitadel plan` and `zitadel apply` now check the SSO configuration across files before anything is sent, and stop with one error that names the file, the steps and the name at fault, and what to change. It reports what the plan touches and the files those reference, so an older mistake in an unrelated file does not stop an edit. It catches a step that offers a provider its user schema does not list, or when SSO is off; a schema that lists a provider with no connection file; a step that offers providers but does not route every outcome (a `user_already_exists` route that carries an action does not count); a claim mapping that fills nothing the schema defines; a mapping or `verified_claims` key that names a property no schema has (a top-level name, not a dotted path); and a `verified_claims` key with no `claim_mapping` row. Two connection files with the same slug or the same project variable stop `plan` and `apply` too, as part of that check. A connection that cannot create users needs only `sso_authenticated` routed and no claim mapping. `@zitadel/config/validate` is now one validation library: `validateFlowDefinition` for a single flow and its schema, and the new `validateProject` for the whole working tree, with every rule named once in a typed registry. `FlowValidationRuleId` is now `FlowRuleId`; the old name stays as a deprecated alias.

  Connection files are held to the platform too, and these checks are not turned off by `ZITADEL_SKIP_FLOW_VALIDATION`, which switches off flow validation and the cross-file check above. A `client_id` or `client_secret` that names a project variable must find it: a missing one fails with `E_CREDENTIAL_MISSING`, a client secret that is not a secret variable, a client id that is a secret one, or one variable for both is refused. Editing the `slug`, `protocol`, `oidc.issuer`, the OAuth2 endpoints or `subject_claim` of a connection that was already applied (an absent OIDC `subject_claim` reads as `sub`) is refused with the field and file named. `plan` stops when the project's variables or an edited connection's stored copy cannot be read, instead of skipping the checks.

  A removed connection file is reported apart from the changes, because the platform cannot delete it yet: `plan --json` and `apply --json` carry `unsupported_deletions` (a count, with the files in `unsupported_deletion_files` on `apply`), the headline no longer says "no changes", and `apply` no longer says everything is in sync. A renamed connection file is planned and reported as a move (`move` in `changes`, with `moved_from`), shown as a diff against the stored connection.

- [#1683](https://github.com/zitadel/nextgen/pull/1683) [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553) Thanks [@vitorbari](https://github.com/vitorbari)! - A flow definition names its user schema by `objectType` and runs against the project's newest revision of it. `POST /flow_definitions` still accepts a schema id and stores the `objectType` it names, so reading a definition back returns the `objectType`.

  The default login flows name `human-user`, and `getDefaultLoginFlow` no longer takes `userSchemaUrl`. `zitadel sso enable` finds a flow that names its schema by `objectType`, and the console links a flow to the revision it runs against.

- [#1809](https://github.com/zitadel/nextgen/pull/1809) [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b) Thanks [@wim07101993](https://github.com/wim07101993)! - Identity provider connections are OIDC only. The `oauth2` protocol is removed
  from the connection schema and the API, together with the `supplementary_fetch`
  strategy and the `"$supplementary_fetch"` value in `verified_claims`. The
  engine never served either, so such a connection showed a sign-in button that
  could not work.

  Breaking for stored data: the server's next start deletes every `oauth2`
  connection stored by an earlier release, with its revisions and identity links.

  `POST /idps` now refuses, at create and at revise, an OIDC connection the engine
  could not start a sign-in with: an `oidc` block that sets an endpoint without
  the others fails with `400 idp.endpoints_partial`, and the error details list
  the missing endpoints. Set no endpoint and let discovery fill them, or set
  `authorization_endpoint`, `token_endpoint`, `jwks_uri`, and `userinfo_endpoint`
  (`userinfo_endpoint` may be left out when `id_token_mapping` is on). Nothing is
  stored, and a revise leaves the current revision unchanged. `zitadel plan`
  reports the same problem before anything is applied, and `zitadel apply` names
  the missing endpoints when the server refuses one.

- [#1734](https://github.com/zitadel/nextgen/pull/1734) [`70dae57`](https://github.com/zitadel/nextgen/commit/70dae57fd8b4256a6be18f69deb633676f25b923) Thanks [@vitorbari](https://github.com/vitorbari)! - A user schema must declare `objectType`. `POST /schemas` refuses one without it, and the shipped user-schema meta-schema requires it.

### Patch Changes

- [#1756](https://github.com/zitadel/nextgen/pull/1756) [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel plan` now rejects an `http` `typography.font_url` with the message `zitadel apply` gets from the server: `typography.font_url must be an absolute https URL`. It no longer adds that http is allowed for loopback development hosts, which holds for logo and hero URLs but never for a font stylesheet.

- [#1730](https://github.com/zitadel/nextgen/pull/1730) [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57) Thanks [@fforootd](https://github.com/fforootd)! - The branding README that `zitadel branding eject` writes into `.zitadel/branding/` no longer says that every sign-in page `zitadel setup` generates loads `typography.font_url`. Setup generates page-variant sign-in pages, which load it, only when it creates a Next.js or Nuxt app itself; everywhere else the login runs as a widget, and your page loads the font.

- [#1756](https://github.com/zitadel/nextgen/pull/1756) [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d) Thanks [@fforootd](https://github.com/fforootd)! - The flows README that `zitadel setup` writes into `.zitadel/flows/` now calls each file a flow definition, and the one `<zitadel-login>` runs without `flowName` the project default, as the `zitadel flow-definitions` commands and the `@zitadel/components` README do. Its advice for keeping the current project default reads the same as the `zitadel plan` warning.

- [#1730](https://github.com/zitadel/nextgen/pull/1730) [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57) Thanks [@fforootd](https://github.com/fforootd)! - The flows README that `zitadel setup` writes into `.zitadel/flows/` no longer suggests selecting a flow in the login widget by its `audience`. `<zitadel-login>` sends no app or team hint, so it runs the flow named by `flowName`, or else the newest active revision without an `audience` that serves the requested purpose; an `audience` only keeps a flow out of that default, and a scoped flow is still served when no unscoped flow serves the purpose. If you scoped a flow so the widget would pick it, pass its `name` as `flowName` instead. The README also says that older revisions stay active, so an `audience` added after a flow was applied without one doesn't take that earlier revision out of the default.

- [#2052](https://github.com/zitadel/nextgen/pull/2052) [`e49233f`](https://github.com/zitadel/nextgen/commit/e49233fd536fd1504242ff458a19af55d4d2a09e) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A login flow submission now must name an action the current step declares. Any other name, including an empty one and the outcome names `user_not_found`, `user_already_exists`, `sso_user_not_found` and `sso_authenticated`, is refused with 400 `flow.invalid_action` before the identifier is checked. Before, a client could send an outcome name as the action and take the route the step keeps for that outcome, for example reaching the end of the flow without proving a sign-in factor. Flow definitions, and the `@zitadel/config` validator, now reject a step action named after one of these outcomes; rename such an action before you apply the definition.

- Updated dependencies [[`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0), [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b), [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9), [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596), [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9), [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be)]:
  - @zitadel/api@1.0.0-alpha.26

## 1.0.0-alpha.25

### Minor Changes

- [#1281](https://github.com/zitadel/nextgen/pull/1281) [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d) Thanks [@mridang](https://github.com/mridang)! - Add social sign-in to the CLI. `zitadel sso enable --provider google` configures an identity provider on an existing Project: it says what to register with the vendor and at which redirect URI, takes the client id and secret, writes `.zitadel/idps/<slug>.json`, enables `sso` on the user schema, and adds the provider button plus the steps and routes a provider round trip needs to every login flow that runs against that schema. The client secret is never a flag — it is prompted for, or piped in on stdin for a scripted run — and never written to disk: only its `${{ NAME }}` reference reaches the connection file, and the value is published to the Project as an encrypted variable, which is where the engine resolves it from. `zitadel setup` asks the same question during onboarding, so a Project can start with Google rather than adding it afterwards, with `--sso` and `--sso-client-id` for scripted runs. Everything so far is local: publishing the connection needs identity provider support on the server, which is not in this release, so `apply` cannot upload a connection file yet and deleting one is not supported either. Enable the provider once that support ships.

- [#1287](https://github.com/zitadel/nextgen/pull/1287) [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b) Thanks [@mridang](https://github.com/mridang)! - Render the identity providers a login step offers. A new `<zl-sso-providers>` atom draws one button per entry in the step's `sso_providers`, choosing one submits the reserved `sso` action with that connection's id, and the orchestrator follows the `redirect_url` the engine answers with — a new `zitadel-flow-redirect` event, kept separate from `zitadel-flow-complete` because nobody is signed in yet and the flow resumes when the provider returns. Every SDK forwards it, as `onFlowRedirect` in React, Solid and Svelte, `flowRedirect` in Vue and Angular, and `onFlowRedirect$` in Qwik. The atom is driven entirely by the step's data: a mark is looked up by the connection's `template` (Google ships one), and a template without one still gets a working button rather than a wrong logo, which is what a tenant's own OIDC connection will always look like. Copy for the provider buttons and for the `register-sso` and `sso-conflict` steps is added to every builtin locale, and `applySsoProviders()` in the mock API package lets a test or playground offer providers the way a project that ran `zitadel sso enable` does. The shipped `centered` and `minimal` designs carry the provider block; the retired split and hero designs ([#1039](https://github.com/zitadel/nextgen/issues/1039)) do not, so a tenant still on a revision published from one of those sees no provider buttons until it moves to `centered` or `minimal`.

- [#1281](https://github.com/zitadel/nextgen/pull/1281) [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d) Thanks [@mridang](https://github.com/mridang)! - A flow step's `on_success` accepts `create_user_with_sso` alongside `create_user`, so a login flow that registers a user from an external identity can be authored, validated and stored. The engine handler is not wired yet: a step that reaches it fails with a flow integrity error naming the mutation rather than creating anything, and no flow can reach it while SSO submissions are refused.

- [#1365](https://github.com/zitadel/nextgen/pull/1365) [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1) Thanks [@grvijayan](https://github.com/grvijayan)! - A flow step offers at most 20 `sso_providers`. The flow definition API and
  the editor schema both reject a longer list. The render reads the step's
  whole slug set in one lookup instead of one per slug; the rendered step is
  unchanged.

  **Breaking:** creating a flow definition whose step lists more than 20
  provider slugs now fails with a 400. No shipped flow comes near the bound.

- [#1392](https://github.com/zitadel/nextgen/pull/1392) [`77369ca`](https://github.com/zitadel/nextgen/commit/77369ca215600478d8f56740406ce9f52cf09d00) Thanks [@vitorbari](https://github.com/vitorbari)! - Password managers and browser autofill now work across the sign-in and
  registration screens, including the two-step layouts where the password is
  asked for on its own.
  - The login reads the `autocomplete` token the server sends for each field
    instead of guessing from the field or step name, so a renamed identifier
    property or a renamed step gets the right token.
  - A step that asks for the password alone now carries the identifier collected
    earlier, hidden in the same form, so a manager saves the two as one
    credential and offers to fill them together next time.

  Ejected templates pick this up by replacing their `autocomplete` guesswork with
  the field's own `autocomplete` value; the hidden identifier needs no template
  change.

- [#1371](https://github.com/zitadel/nextgen/pull/1371) [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The flow definition schema and plan-time validation use the renamed SSO outcomes: `sso_authenticated` (was `callback`, required on a step that offers `sso_providers`) and `sso_user_not_found` (was `identity_unknown`). Rename these transition keys in your flow definitions. `user_already_exists` keeps its name: the SSO collision shares it with the typed one. Plan-time validation now refuses `purpose` or `action` on the `sso_authenticated` and `sso_user_not_found` transitions.

### Patch Changes

- [#1402](https://github.com/zitadel/nextgen/pull/1402) [`c363d18`](https://github.com/zitadel/nextgen/commit/c363d1809bf2b8032178ea04e031d50cc365f71b) Thanks [@grvijayan](https://github.com/grvijayan)! - Flow definition validation now refuses an action named `sso`, on the server
  and in `@zitadel/config`. The engine treats a submission with that action as
  an external sign-in, so a navigate action of that name validated and then
  failed every submission with `flow.invalid_action`. An sso submission on an
  attempt that is already handed off answers `409` with
  `att.already_handed_off` instead of `500`.

- [#1403](https://github.com/zitadel/nextgen/pull/1403) [`b44b907`](https://github.com/zitadel/nextgen/commit/b44b907bd50fd244440999b8386a79d132b58f1c) Thanks [@grvijayan](https://github.com/grvijayan)! - The ejected `centered` branding design matches the bundled default template
  again: the card carries `zl-card--terminal` on a terminal step, so the success
  screen's heading is centred like in the login the components package ships.
- Updated dependencies [[`3937a77`](https://github.com/zitadel/nextgen/commit/3937a7724380c0e59ff039e946053945a8e6475d), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1), [`6821cc6`](https://github.com/zitadel/nextgen/commit/6821cc62356ef75cce936907d203470f35cd1a9a), [`7897a77`](https://github.com/zitadel/nextgen/commit/7897a77cd7963591827bf1427574f0bb0b2df827), [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e), [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9), [`b208b0c`](https://github.com/zitadel/nextgen/commit/b208b0c7635b7c146c0fa7294ead08c92eba6cd2), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010)]:
  - @zitadel/api@1.0.0-alpha.25

## 1.0.0-alpha.24

### Minor Changes

- [#1297](https://github.com/zitadel/nextgen/pull/1297) [`7165d73`](https://github.com/zitadel/nextgen/commit/7165d73f8d13f8f4aac94858ee5e918b5700c773) Thanks [@peintnermax](https://github.com/peintnermax)! - Setup no longer applies a login template, and the template catalog keeps
  only widget structure.
  - `zitadel setup` drops the "How should the login look?" question and the
    `--design` flag; passing `--design` now fails with `E_VALIDATION` and a
    hint pointing at app-side theming and `branding eject`. It embeds the
    maintained login component (a starting page for a new app, a drop-in for an
    existing one), writes nothing under `.zitadel/branding/`, and publishes no
    branding revision. The JSON envelope
    drops `data.design`, the summary drops the "Login design" row, and the next
    actions point at theming the component from your app, with
    `branding eject` as the opt-in for owning its template.
  - `zitadel branding eject --design` now offers `centered` (the default card)
    and `minimal` (the same form without card chrome). `split`, `split-right`
    and `hero` are removed: they were page layout around the same card, which
    belongs in your application, and asking for one fails with `E_VALIDATION`
    and a hint saying so. `BRANDING_DESIGNS` in `@zitadel/config`
    shrinks accordingly.
  - Revisions already published from `split`, `split-right` or `hero` keep
    rendering; the login still ships their chrome. The API reference for
    `Branding.layout` no longer lists the retired designs.

### Patch Changes

- [#1332](https://github.com/zitadel/nextgen/pull/1332) [`6524178`](https://github.com/zitadel/nextgen/commit/6524178cc74251da3d454451fdef45063fabce86) Thanks [@bastionstack](https://github.com/bastionstack)! - The `README.md` that `zitadel branding eject` writes into `.zitadel/branding/` now describes `branding.json` as it behaves: `layout` is not read by the shipped login template, fonts are set with `typography.font_family` and `typography.font_url`, `zitadel plan` probes `logo_url` and `hero_url`, `{% mandatory_gates %}` restores missing required fields and the primary action, and the "Secured with Zitadel" mark is always shown and can be placed with an anchor in the template. The `layout`, `hero_url`, `typography.font_url` and `theme` descriptions in the API reference and editor schema say the same, as does the `zitadel plan` error for a missing `{% mandatory_gates %}` tag.

- Updated dependencies [[`91b1eb6`](https://github.com/zitadel/nextgen/commit/91b1eb653fc00633cf64e9d93c9edf73e3687933), [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45), [`e61c854`](https://github.com/zitadel/nextgen/commit/e61c8545f06ce9ebe25e7f2e0d344cb6f8efb0d0), [`f2e81dd`](https://github.com/zitadel/nextgen/commit/f2e81dd84af7e47c06c084365dea983ee59a305b)]:
  - @zitadel/api@1.0.0-alpha.24

## 1.0.0-alpha.23

### Minor Changes

- [#1218](https://github.com/zitadel/nextgen/pull/1218) [`40025fe`](https://github.com/zitadel/nextgen/commit/40025feb3d9a7154db7d1348043248dbd42f5d6c) Thanks [@bastionstack](https://github.com/bastionstack)! - Shared contrast rules for branding palettes.

  `@zitadel/config/branding-contrast` names the pairs a login surface puts next to each other, the ratio each has to reach, and measures a palette against them — a shared rule for whatever comes to enforce or display it. Warnings only: a failing pair never blocks saving or publishing. Thresholds are WCAG 2.2 AA, 4.5:1 for text and 3:1 for the outline of a control. `contrastIssues()` returns one entry per failing pair per side, keyed by a stable pair id.

  `@zitadel/config/css-color` resolves the colour forms a palette accepts to sRGB. Every form the contract stores is measurable: named colours, hex with alpha, `rgb`, `hsl`, `hwb`, `lab`, `lch`, `oklab`, `oklch`, `color()`, and `color-mix()` including its percentage and hue-interpolation rules. `currentColor` resolves against the colour the caller says it inherits, which for a palette is the side's own text.

  Translucent values are composited before measuring, since the ratio depends on what a value sits on. A pair whose backdrop is unknowable — a translucent page background, with the host application behind it — is reported as unchecked rather than passed.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - A branding descriptor now points at its login template with `"liquid_template": { "$file": "./login.liquid" }` instead of a separate `liquid_template_file` key. The CLI replaces any `$file` reference with the file's content before publishing and writes the published value back into the file afterwards. `branding eject` and `setup --design` scaffold the new form, and a descriptor that still carries `liquid_template_file` fails `zitadel plan` with a hint showing the replacement.

- [#1179](https://github.com/zitadel/nextgen/pull/1179) [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71) Thanks [@vitorbari](https://github.com/vitorbari)! - An embedded widget no longer injects the tenant font stylesheet into the
  embedding application's document. The widget applies `typography.font_family`
  and leaves loading the face to the page around it; a Zitadel-served page still
  injects, because it owns its own document.

  `typography.scale` and `shape.logo_scale` no longer declare a schema `default`,
  so an omitted key stays omitted through decoding rather than being persisted as
  an explicit `1`.

  `zitadel plan` now applies the server's URL rules to `typography.font_url` and
  rejects credentials in any branding URL, so a value that would fail on publish
  fails locally first.

- [#1179](https://github.com/zitadel/nextgen/pull/1179) [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71) Thanks [@vitorbari](https://github.com/vitorbari)! - Branding revisions carry login appearance.

  `theme` publishes complete `light` and `dark` sides, each with its own logo and
  semantic palette; neither side inherits from the other, and a side that is not
  published is never resolved. `typography` names one face for body and headings
  plus the stylesheet that loads it. `shape` carries a corner radius — a preset
  name or a pixel value — along with density and a logo scale.

  `font_url` becomes writable and moves onto `typography`, beside the family it
  loads. It is stored, not injected: an embedded widget applies the family and
  relies on the embedding page having loaded the face.

  Appearance values are held to an allowlist, because the widget writes them into
  a CSS declaration. A colour must be hex, a colour name, or a colour function; a
  font stack must be identifiers or quoted names. `url()` and `var()` are
  rejected, asset URLs may not carry credentials, and colours, font stacks and
  URLs all have length caps. The contract states the same shapes as a JSON Schema
  `pattern`, so generated clients reject them too.

  Revisions published before these fields existed keep working and use the
  maintained defaults.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - The branding and flow definition editor schemas now flag what the server rejects: asset URLs that carry `user:password@`, `typography.font_url` without `typography.font_family`, a terminal step that also collects or acts, a step that does nothing, `sso_providers` without a `callback` transition, and a transition that sets both `purpose` and `action`. The API client's Zod schemas reject credentials in branding asset URLs, and `zitadel plan` measures asset URL length in bytes, as the server does.

- [#1260](https://github.com/zitadel/nextgen/pull/1260) [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8) Thanks [@mridang](https://github.com/mridang)! - A flow step now names the identity providers it offers by connection slug: `"sso_providers": ["google"]` instead of `[{ "id": "google", "name": "Google", "template": "google" }]`. The connection under `.zitadel/idps/` owns the display name and template, so renaming a provider there reaches every step without editing the flow. The flow definition API, the editor schema and stored revisions all take the slug list together, and revisions stored with the object form still load, each object read as its `id`. The step the login page receives is unchanged and still carries `{id, name, template}` objects.

  **Breaking:** creating a flow definition with `sso_providers` objects now fails with a 400, and a definition read back lists slugs instead of objects. Send the connection slug in place of each object. No shipped flow uses `sso_providers` and the engine does not act on it yet, so nothing that works today stops working.

- [#1156](https://github.com/zitadel/nextgen/pull/1156) [`84d1c4b`](https://github.com/zitadel/nextgen/commit/84d1c4b7dc636dc4439c0ee7a21eee8ecad44f36) Thanks [@grvijayan](https://github.com/grvijayan)! - Social login gets its configuration contracts. `zitadel setup` now copies two more dialect files into `.zitadel/meta/`: `idp-connection.json`, the schema for a provider connection file, and `sso-auth-method.json`, the shape of the `sso` slot in a user schema. A user schema with `sso.enabled: true` must now list the connection slugs its users may sign in with under `sso.providers`, and a disabled slot must not carry the list. In a flow definition, `identity_unknown` is a reserved transition outcome that switches a login flow to register when a provider returns an unknown user.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - A property in a user schema may carry a `$schema` keyword with any URI again. The user meta-schema no longer pins it to the JSON Schema 2020-12 draft URL, which the document already declares at its top level.

### Patch Changes

- [#1116](https://github.com/zitadel/nextgen/pull/1116) [`f118796`](https://github.com/zitadel/nextgen/commit/f118796f01af9e90be00f3313f1f9fc5ab407b4b) Thanks [@grvijayan](https://github.com/grvijayan)! - Flow definitions sync as revisions. An edited flow file plans as a `revise` and `apply` publishes a new immutable revision instead of updating in place. A schema revise re-publishes the flows pinned to it with the new `user_schema` in the same run. Removing a flow file no longer deletes the flow on the platform; `apply` fails with `E_NOT_IMPLEMENTED` instead.

- [#1217](https://github.com/zitadel/nextgen/pull/1217) [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea) Thanks [@grvijayan](https://github.com/grvijayan)! - The identity provider connection endpoints are now part of the API contract, and the generated clients carry them.

  `POST /idps` creates or revises a connection document. If the slug does not already exist, a new connection is created. If a connection with that slug already exists, a revision is created. `POST /idps/query` pages through a project's connections. `GET /idps/{id}` reads one connection at its newest revision. `GET /idps/{id}/revisions` lists a connection's revisions newest first. `GET /idps/revisions/{revision_id}` reads one revision.

  The request and response bodies mirror the `idp-connection.json` schema, so a connection is typed the same way in a client as it is in a `.zitadel/idps/<slug>.json` file.

  No handler ships yet. Until the handlers ship, calling one of these endpoints returns 500 with the `internal` code.

- Updated dependencies [[`3a10eb6`](https://github.com/zitadel/nextgen/commit/3a10eb61dd7e597ccd5b62d8a39453fb7645673e), [`f8c5a24`](https://github.com/zitadel/nextgen/commit/f8c5a24aa87015e722f2f6ecfb276b839d46f4de), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`583a8ed`](https://github.com/zitadel/nextgen/commit/583a8ed0c6142539539eb6e082de8dbfe11a3246), [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8), [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea), [`85fb5ab`](https://github.com/zitadel/nextgen/commit/85fb5abc1edd8699b86898e57d31c4938a6228a5), [`8fc4472`](https://github.com/zitadel/nextgen/commit/8fc44720d0b93f6d5450bff85cb8ed984712156a), [`b70e520`](https://github.com/zitadel/nextgen/commit/b70e52035b433e7c3293c54be43352bb59e78dc2), [`ce3c67c`](https://github.com/zitadel/nextgen/commit/ce3c67c10b7ef7f20a30335fedb07325b6146cad)]:
  - @zitadel/api@1.0.0-alpha.23

## 1.0.0-alpha.22

### Minor Changes

- [#1169](https://github.com/zitadel/nextgen/pull/1169) [`c7c737a`](https://github.com/zitadel/nextgen/commit/c7c737a32dd62368161db2ab90d93af800c07198) Thanks [@bastionstack](https://github.com/bastionstack)! - Land the claim page on sign-up with a claim-window countdown, drop passkeys from the shipped default login flow, and fix three sign-in surface defects found in design QA.

  A developer opening a claim link from `zitadel claim` normally has no account on the deployment yet, so the claim page now enters the flow with `purpose="register"`; the register step's own `sign_in` action carries the returning developer back. Beside every state of that page it shows how long the project can still be claimed, read from the new unauthenticated `GET /projects/{project_id}/claim/window?challenge_id=...`, so an expired claim _link_ no longer reads as an expired _project_. The sign-in widget grows an `attribution-trailing` slot for it: the design has always drawn a badge beside the "Secured with Zitadel" trustmark, and the widget could not fill it because nothing on a flow response carries a duration — a host that has one can now put it there, and an embed that ignores the slot renders exactly as before.

  The shipped `password-first` login flow no longer offers `passkey` on `identifier`/`password` or `passkey_register` on `register` — the passkey legs proved unreliable in testing, and the `passkey-first` preset remains the way to offer them.

  Three fixes to the sign-in surface itself: the alert's error icon keeps its 16px size and centres on the first line of text instead of shrinking under a long message and floating above a short one; a terminal step that is about to navigate no longer paints a "you are signed in" screen the host immediately replaces, so one sign-in produces one confirmation; and the sign-up card gains the subtitle every other step already had.

### Patch Changes

- Updated dependencies [[`82186ce`](https://github.com/zitadel/nextgen/commit/82186ce7da8dd96cd0f178a3a7c9994d7ee00cea), [`af21963`](https://github.com/zitadel/nextgen/commit/af21963a99d6f827699249fa524fbc64f2e6baab)]:
  - @zitadel/api@1.0.0-alpha.22

## 1.0.0-alpha.21

### Patch Changes

- Updated dependencies [[`a59b288`](https://github.com/zitadel/nextgen/commit/a59b288e4e52a3274c1ab4b5e4c241f1083aac6b), [`7a06425`](https://github.com/zitadel/nextgen/commit/7a06425a1b30a448bf05da8d870bd4570d304060)]:
  - @zitadel/api@1.0.0-alpha.21

## 1.0.0-alpha.20

### Minor Changes

- [#988](https://github.com/zitadel/nextgen/pull/988) [`0a9a5af`](https://github.com/zitadel/nextgen/commit/0a9a5afd0336382ca8ebef9c646f09acde2d7ada) Thanks [@livio-a](https://github.com/livio-a)! - Login flows resolve the identifier from the schema's designation: a flow field carries the identifier challenge only when it names the schema-root `x-identifier` property. Other unique properties keep their uniqueness for storage but are no longer treated as login identifiers.

- [#987](https://github.com/zitadel/nextgen/pull/987) [`4a8d546`](https://github.com/zitadel/nextgen/commit/4a8d546d8abd6902f2e19c50e8b980f91451bbfd) Thanks [@livio-a](https://github.com/livio-a)! - User schemas can now declare their identity: the schema-root `x-identifier` keyword names the leaf property whose value identifies a user, and `x-display` lists the property paths that render the display name. Inline schema uploads validate the designations — every designated property must exist and declare a scalar type, the identifier must additionally be unique within the project, and a schema that enables password authentication must designate an identifier, since password verification is unreachable without one. The shipped default human-user schema designates `email`.

### Patch Changes

- [#913](https://github.com/zitadel/nextgen/pull/913) [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b) Thanks [@bastionstack](https://github.com/bastionstack)! - fix: the `split`, `split-right` and `hero` designs keep "Secured with Zitadel" 24px below the card, as the centred design does. It hung off the page-shell footer, which spans both panes, so the brand pane's height decided the distance — over 100px on a tall pane. Those templates now carry a `data-zl-attribution-anchor` in their form column; a template without one still uses the footer slot. The split brand pane is also smaller: `--zl-spacing-8` block padding, and an 18rem placeholder with `--zl-split-hero-max-height` tracking it at 22.5rem.

- Updated dependencies []:
  - @zitadel/api@1.0.0-alpha.20

## 0.1.0-alpha.19

### Minor Changes

- [#804](https://github.com/zitadel/nextgen/pull/804) [`4e04e5f`](https://github.com/zitadel/nextgen/commit/4e04e5fb2a9585669b75d2b188b0966bfb23f4e7) Thanks [@vitorbari](https://github.com/vitorbari)! - `zitadel plan` understands nested user-schema properties. A step naming a leaf
  by its dotted path validates locally the way the server validates it, an
  object- or array-typed property is reported as not collectable, and a required
  object counts as covered when a step collects one of its leaves. Collecting into
  an optional object brings its own `required` list into force, since the object
  only exists in the document because one of its leaves was collected. A property
  declaring `properties` or `items` without a `type` keyword is an object or an
  array, and is reported the same way as one that spells its type out — including
  when its `type` is the nullable union `["null", "object"]`.

  Field names are matched against the schema's own properties only, so a step
  naming an inherited member such as `toString` is reported as not a property in
  the user schema instead of validating clean.

- [#901](https://github.com/zitadel/nextgen/pull/901) [`433f81c`](https://github.com/zitadel/nextgen/commit/433f81cffc3e3e8499c555aa45b2a45aa557916f) Thanks [@vitorbari](https://github.com/vitorbari)! - User schemas can now declare `x-audit: true` on a property, allowlisting that
  attribute's value for audit event payloads. Payloads stay deny-by-default:
  without it, an attribute contributes its key but never its value.

  `x-verify`, `x-editable`, `x-sensitive` and `x-mfa` are no longer part of the
  dialect. Nothing read them. A schema that still carries one keeps validating,
  since a property accepts annotations the dialect does not name, but they are no
  longer documented or offered by editor completion.

### Patch Changes

- [#874](https://github.com/zitadel/nextgen/pull/874) [`c2888bd`](https://github.com/zitadel/nextgen/commit/c2888bdfd3c2a21fefd76a9b7fa80507d97cd88b) Thanks [@fforootd](https://github.com/fforootd)! - Branding asset URLs (`logo_url`, `hero_url`) may now use plain `http://` with canonical loopback hosts (`localhost`, dotted-decimal `127.0.0.0/8`, `[::1]`) so local development can serve login assets straight from the app's own dev server. The login component preserves those URLs only when it also runs on a loopback HTTP page; public pages and every other URL field remain HTTPS-only. The CLI plan, server save, editor, and component gates now enforce the same syntax and explain the carve-out when rejecting a URL.

- [#886](https://github.com/zitadel/nextgen/pull/886) [`61a0eee`](https://github.com/zitadel/nextgen/commit/61a0eee0abb310a834d94b72a74f351035021be8) Thanks [@fforootd](https://github.com/fforootd)! - A branding asset URL that is well-formed but unreachable no longer fails
  silently. `logo_url` / `hero_url` cleared every gate — the CLI's shape check
  and the server's save gate — published a revision, and then rendered as a 0×0
  `<img>`: no plan output, no apply output, no console error.

  Three changes close that hole:
  - `plan` and `apply` probe each asset URL (HEAD, 2.5s budget, in parallel) and
    emit a non-blocking warning when it is unreachable, returns a non-2xx
    status, or answers with something that is not an image. Advisory by design —
    the machine planning is not necessarily the machine rendering the login
    page — so it never fails a run. Set `ZITADEL_SKIP_ASSET_PROBE` to turn it
    off (offline, air-gapped CI, a CDN that only resolves from production) and
    `ZITADEL_ASSET_PROBE_TIMEOUT_MS` to retune the per-URL budget. Only public
    HTTPS destinations are contacted and redirects are re-validated;
    loopback/private/internal targets remain inconclusive rather than becoming
    network requests from the machine running the plan.
  - The login UI hides an asset that fails to load and restores either the split
    designs' decorative placeholder or the shipped design's authored no-logo
    content, so a broken asset degrades to the same result as no asset instead
    of a blank pane or missing compact brand. Templates could not do this
    themselves: they are DOMPurify-sanitised and inline `onerror` is stripped.
  - Branding revisions can now carry plan warnings at all; previously only
    create/update actions could, and branding is revisioned.

  Two readability fixes ride along. A branding `plan` no longer dumps the whole
  inlined Liquid template as one escaped line: an unchanged multi-line field
  renders as `(<n> lines, sha256:…)` and a changed one as a real line diff. And
  the branding dialect file scaffolded into `.zitadel/meta/` now spells its
  command mentions the way the generated app can run them
  (`npx @zitadel/cli@<version> apply`), matching the READMEs — the bare
  `zitadel apply` in the editor tooltip named a command that does not exist
  there.

- [#872](https://github.com/zitadel/nextgen/pull/872) [`79f5ce1`](https://github.com/zitadel/nextgen/commit/79f5ce1db6b36baab85944a667072f1936880704) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded `.zitadel/**` READMEs now show runnable `npx @zitadel/cli@<version> …` commands instead of the bare `zitadel` command, which does not exist inside a generated app. The branding dialect now explains that `layout` is the degrade preset (`centered`/`split`), not the design name — switch designs with `branding eject --design`. The branding README shows exactly where `logo_url`/`hero_url` go (and that custom fonts aren't configurable there yet), and the setup summary surfaces the `.zitadel/` customization entry points (user schema, login flow, login template) and pairs the chosen design's wizard label with its slug (e.g. "Split (reversed)" → `split-right`) so you can confirm the selection applied.

- [#856](https://github.com/zitadel/nextgen/pull/856) [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344) Thanks [@fforootd](https://github.com/fforootd)! - The package documentation now matches what the packages actually do. The Next and Nuxt guides drop the removed `api-base` attribute in favor of `configureZitadel()` and the `project` property; the Nuxt guide documents the Nuxt module (what `zitadel setup` wires) with its real options and the `useAuth()` / `useZitadelProject()` composables, alongside the hand-rolled middleware path with its full option set. `@zitadel/sdk-core` and `@zitadel/api` gain real documentation of their entry points, `@zitadel/config` gains a package README, and the SPA guides document the `ZitadelSession` card and point local no-proxy experiments at the local runtime's actual default port (8080). The flow-editing guide copied into `.zitadel/flows/` no longer suggests cross-flow `switch`/`pivot` transitions, which the runtime does not execute yet, and API examples use the real prefixed ID format (`proj_…`, `team_…`) instead of a retired naming scheme.

- [#822](https://github.com/zitadel/nextgen/pull/822) [`41f6a0a`](https://github.com/zitadel/nextgen/commit/41f6a0a7c60e28a9adecfa9d72b964a305f7ba3d) Thanks [@vitorbari](https://github.com/vitorbari)! - Drop `position` from `x-auth-methods` entries; `enabled` is now the only key. The
  user schema declares which authentication methods a user type supports.
  Presentation concerns such as the order methods are offered in belong to the flow
  engine, which takes them from the order of a step's actions in the flow
  definition.

  An auth-method entry now sets `additionalProperties: false`, matching the
  enclosing `x-auth-methods` object, which already rejects unknown method keys. A
  schema that still carries `position` fails validation instead of being accepted
  with the field ignored.

- [#829](https://github.com/zitadel/nextgen/pull/829) [`fc3d154`](https://github.com/zitadel/nextgen/commit/fc3d154f2fabb722c6f94633fd6c10bc60d0a657) Thanks [@fforootd](https://github.com/fforootd)! - Preserve purpose across in-card navigation: a flow transition can declare a
  local `purpose` (`{"target": "register", "purpose": "register"}`), and taking
  it moves the flow's dispatch mode while the original purpose stays pinned.
  The default login flow (and the passkey-first preset) now ship visible
  "Sign up" / "Sign in" navigations on their entry steps built on this —
  previously the only in-card path to registration was submitting an unknown
  email. Validators (server-side and `@zitadel/config`) enforce that the purpose
  is one the definition serves, that the transition targets that purpose's entry
  step, and that `purpose` never combines with the cross-flow `action`. Navigate
  actions now also clear a pending passkey challenge, so an abandoned prompt
  cannot re-attach after navigating away.

  Existing scaffolded apps keep their local `.zitadel/flows/default-login.json`
  unchanged (local config stays authoritative). To adopt the in-card
  navigations, add the two navigate actions and their purposed transitions to
  your flow file — or re-eject the default — then `zitadel plan` / `apply`.

- [#784](https://github.com/zitadel/nextgen/pull/784) [`9ef7096`](https://github.com/zitadel/nextgen/commit/9ef709667f1a6f7bd5126491bf4039a34a43a792) Thanks [@vitorbari](https://github.com/vitorbari)! - Schema normalization descends into nested `properties` when comparing local
  config against the platform. Spelling out a property default (`x-editable: true`,
  `x-sensitive: false`, `x-mfa: false`), applying, then removing it is a no-op —
  but on a nested property the comparison could not tell, so `plan` reported a
  change on every run and `apply` republished a revision each time.

  State hashes are computed over the normalized form, so a schema that spells out
  a default on a nested property hashes differently than it did before. The first
  `plan` after upgrading reports a revision for that schema with an empty field
  diff, and `apply` publishes it and re-pins the flows that reference it. It
  happens once — the new hash is stored and every later run is a skip. Schemas
  without a spelled-out nested default are unaffected.

- [#873](https://github.com/zitadel/nextgen/pull/873) [`37e9cb9`](https://github.com/zitadel/nextgen/commit/37e9cb903943d34eebadfb44457872892f296823) Thanks [@fforootd](https://github.com/fforootd)! - Split-family login designs now look intentional out of the box. The brand pane renders a token-gradient placeholder panel until `branding.json` names a `logo_url`/`hero_url`, so a fresh `split`/`split-right` eject reads as a split layout instead of a lonely off-centre card. The "Secured with Zitadel" attribution now aligns under the form column in split-family designs (it previously centred across both panes) and recentres when the layout collapses to a single column on narrow containers.

- Updated dependencies [[`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344), [`fc3d154`](https://github.com/zitadel/nextgen/commit/fc3d154f2fabb722c6f94633fd6c10bc60d0a657), [`e26f376`](https://github.com/zitadel/nextgen/commit/e26f37617f5d3a3f92f00c07aad89a98ee9d754f)]:
  - @zitadel/api@0.1.0-alpha.19

## 0.1.0-alpha.18

### Minor Changes

- [#783](https://github.com/zitadel/nextgen/pull/783) [`418457f`](https://github.com/zitadel/nextgen/commit/418457f7407c712f3ff02b30df014fbf12e03d23) Thanks [@vitorbari](https://github.com/vitorbari)! - A user schema property name must be a single attribute name and cannot contain
  a dot. The rule lives in the user-schema meta-schema and its OpenAPI mirror, so
  an editor validating against the shipped dialect flags it while authoring, and
  the server rejects it on create.

  Nested properties are validated as properties: each is an object describing one
  attribute, with its annotations checked. Generated clients type a user
  property's nested `properties` map as a map of user properties.

- [#563](https://github.com/zitadel/nextgen/pull/563) [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80) Thanks [@fforootd](https://github.com/fforootd)! - Tenant-customizable login templates land end to end (ADR 040): eject a
  design, edit real Liquid, `plan`/`apply` publishes it, and the login
  renders it.
  - `@zitadel/server`: new Branding API (`POST /branding`,
    `GET /branding`, `GET /branding/{id}`) storing immutable per-project
    branding revisions with a lexical template gate (size, encoding,
    `<script>`/`<style>`, inline handlers, `javascript:` URLs, `| raw`).
    Flow responses now resolve the latest revision per project instead of
    the hardcoded default.
  - `@zitadel/api`: generated client and zod schemas for the Branding API.
  - `@zitadel/config`: the authoritative LiquidJS template validator
    (`@zitadel/config/template`), the `branding.json` config dialect
    meta-schema, and the ejectable design catalog (`centered`, `split`,
    `split-right`, `minimal`) with `getDefaultBrandingConfig`.
  - `@zitadel/components`: split/minimal layout chrome for the design
    catalog; the `{% mandatory_gates %}` tag name is now single-sourced
    from `@zitadel/config/template`.
  - `@zitadel/cli`: `.zitadel/branding/` becomes a synced resource — a
    `branding.json` descriptor plus a sibling `login.liquid` the CLI
    inlines on upload. `zitadel branding eject [--design <name>]`
    scaffolds it, `zitadel setup --design <name>` does so at setup and
    publishes revision 1, and `plan`/`apply` validate templates with the
    authoritative validator and publish edits as new revisions.

### Patch Changes

- [#259](https://github.com/zitadel/nextgen/pull/259) [`ff66683`](https://github.com/zitadel/nextgen/commit/ff66683eeb0daa3a12e7d11fed01076ac8c2ba58) Thanks [@peintnermax](https://github.com/peintnermax)! - `<zitadel-login>` maps the browser's back gesture to a step's `kind: "back"` action via a single re-armed History API sentinel entry (no URL changes). Back-navigation is gesture-only: the default template and all shipped branding designs render no visible control for the action, and the kind-based exclusion keeps it out of the generic secondary-button loop. Tenant templates can still render an explicit control from the wire action.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Add the `hero` landing design, a mobile compact brand header for split-family designs, split layout knobs (`--zl-split-columns`, `--zl-split-align`, `--zl-split-brand-mobile`), and a warn-once console signal for missing text keys.

- [#558](https://github.com/zitadel/nextgen/pull/558) [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8) Thanks [@fforootd](https://github.com/fforootd)! - Strip trailing slashes from base URLs with an `endsWith` loop instead of a
  regex CodeQL flags as polynomial on uncontrolled input.

- [#660](https://github.com/zitadel/nextgen/pull/660) [`1395911`](https://github.com/zitadel/nextgen/commit/1395911519a40ceb4e06e8b68729376553d2768d) Thanks [@fforootd](https://github.com/fforootd)! - Update `liquidjs` to 10.27.2. 10.27.1 charges the `pop` filter against
  `memoryLimit` (CVE-2026-55575); 10.27.2 extends that accounting to the
  `join`, `json`, and `inspect` filters.

- [#551](https://github.com/zitadel/nextgen/pull/551) [`2cf426e`](https://github.com/zitadel/nextgen/commit/2cf426e0bbe9d27059d748f16272bd1674408dc0) Thanks [@vitorbari](https://github.com/vitorbari)! - `zitadel setup` now asks "Who will sign in to your app?" and scaffolds the
  matching schema fields: `minimal` (email only), `consumer` (email, given and
  family name), or `business` (adds a `companyName` attribute). `minimal` is the
  default, so the no-flag scaffold now collects **email only** — a deliberate
  slim-down from today's output: given/family name move to `consumer`/`business`,
  and `dateOfBirth` is no longer scaffolded by any use case. The default schema
  and login-flow templates (embedded as the server-side fallback for projects
  created without the CLI) are slimmed to the same email-only baseline, so the
  no-CLI default and the `minimal` use case now agree; the per-field bodies for
  `givenName`/`familyName`/`companyName` move into the config field catalog the
  CLI composes from. This is a second axis alongside the sign-in
  preset ([#448](https://github.com/zitadel/nextgen/issues/448)): the use case owns
  the schema field set, the sign-in preset owns the flow, and the login flow's
  register step is derived from the chosen fields instead of a hard-coded list —
  so the two compose instead of multiplying into a bundle per pair. The
  question is asked before the sign-in preset; non-interactive and scripted
  runs use `--use-case` (defaults to `minimal`, never blocks); the choice is
  recorded in `zitadel.json` for guidance/status only, never behavior. `business`
  is a field set only for now — `companyName` is a plain user attribute with no
  org/team model behind it yet. Every (use case × sign-in preset) pair is
  hygiene-tested against the flow validator.
  The unused, divergent `buildUserSchema`/`fieldPreset` helpers are removed in
  favor of a single source of field defaults.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Flip `<zitadel-login>` to widget-first: the default `variant="widget"` is content-sized, transparent through every layer, injects no default font into the host document, and never steals focus on load — the embedding app owns the page. Dedicated login routes (hosted shell, scaffolded pages) opt into the previous full-page behavior with `variant="page"`. Split-family responsive chrome now keys off the widget's own width via container queries (baseline 2023 browsers), the hero design ships neutral placeholder copy instead of fabricated claims, and split tenants with only a `hero_url` keep a compact banner fallback on narrow widths.

- Updated dependencies [[`7120ce3`](https://github.com/zitadel/nextgen/commit/7120ce328eb9c63bbc6ff0bad0465c7f1f49e602), [`7ea32f8`](https://github.com/zitadel/nextgen/commit/7ea32f82b582e37944535b537940f035bdda8cde), [`2c63b47`](https://github.com/zitadel/nextgen/commit/2c63b47c025e1255683b0b8cd2c48a3e25f79b3a), [`1f66979`](https://github.com/zitadel/nextgen/commit/1f6697956ee81a5a28812905283ddb94f649250f), [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8), [`e0b8d3d`](https://github.com/zitadel/nextgen/commit/e0b8d3d66356f80d658198edccca3d6d77077c29), [`97470b2`](https://github.com/zitadel/nextgen/commit/97470b2d51fdf815463336ffe7999f864e510f13), [`e58a4c1`](https://github.com/zitadel/nextgen/commit/e58a4c1161d11d519d04cb944ab2875270ddc8c2), [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785), [`40c8537`](https://github.com/zitadel/nextgen/commit/40c8537efc12203fce05855b9536500a4a78621a), [`f2cec14`](https://github.com/zitadel/nextgen/commit/f2cec1417437c4f7d33dc4bd2281b802cfebe406), [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80), [`2975c4d`](https://github.com/zitadel/nextgen/commit/2975c4dabec68ac1a8569d6a34960de50dced1b8)]:
  - @zitadel/api@0.1.0-alpha.18

## 0.1.0-alpha.17

### Patch Changes

- [#544](https://github.com/zitadel/nextgen/pull/544) [`79d4179`](https://github.com/zitadel/nextgen/commit/79d417924518c9ea272136db1f46aaf237497999) Thanks [@fforootd](https://github.com/fforootd)! - Fixes from alpha.16 community feedback:
  - Custom schema fields now render a readable label. A property with no
    catalog entry (e.g. `department`, `dateOfBirth`) falls back to a
    humanised name ("Department", "Date of birth") on the form instead of
    leaking the raw `<step>.field.<name>` text key. A catalogued key still
    wins, so localised labels are unaffected.
  - The scaffolded `.zitadel/flows/README.md` no longer contains the
    "Presets" section twice.
  - The `warn/default-flow-swap` plan warning now leads with the impact in
    plain language: the new flow becomes the default for its purposes, and
    every page that does not explicitly set `flow-name` on
    `<zitadel-login>` will start rendering it — scope it via `audience`
    or pin `flow-name` to opt out.
  - The flip-table validation error (login/register entry step missing its
    `user_not_found`/`user_already_exists` transition) now explains who
    gets stuck where: someone without an account would be stuck at
    sign-in instead of being routed to registration, and vice versa. Plan,
    apply, and the server report the same wording.

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.17

## 0.1.0-alpha.16

### Patch Changes

- [#514](https://github.com/zitadel/nextgen/pull/514) [`1eec59e`](https://github.com/zitadel/nextgen/commit/1eec59ee924cc2b12df11f5541d6a2eef8caa6c2) Thanks [@fforootd](https://github.com/fforootd)! - Select a flow definition by name. `<zitadel-login>` gains a `flow-name`
  attribute (`flowName` prop on every framework wrapper) that sends
  `flow_definition_name` on flow start, so a project with several synced
  flows can run a specific one instead of the audience-resolved default.
  An unknown name or a purpose mismatch surfaces as a clear startup error
  naming the attribute. Audience selection itself is now honored and
  deterministic: hinted app beats hinted team beats the newest unscoped
  flow, and a flow scoped to an app/team no longer captures the project
  default. The flows README and plan/apply docs explain how to add and
  select a second flow.

  Because newest-unscoped-wins means a new flow can silently take over the
  default login, `plan` warns on any create of an active, unscoped flow in
  a project that already has flows (`warn/default-flow-swap`, a
  non-blocking `# warning:` line and a `--json` warnings entry) — scope
  the flow via `audience` or pin `flow-name` in the widget to opt out.
  The offline dialect gains the committed `auth-methods`/`auth-method`
  meta-schema copies that `user-schema.json` references, so editors
  resolve the full dialect without network access.

- [#515](https://github.com/zitadel/nextgen/pull/515) [`aeea830`](https://github.com/zitadel/nextgen/commit/aeea83071227816e2bf2d4ee6fb4597c70908459) Thanks [@fforootd](https://github.com/fforootd)! - Disabling passkey in the user schema (`x-auth-methods.passkey.enabled: false`)
  is now enforced for flows. A flow step declaring a `passkey` or
  `passkey_register` action against a schema that does not enable passkey fails
  validation at plan time (and on the server at apply time) with
  `step "…": action "…" offers passkey but "passkey" is not an enabled
authentication method` — the same treatment the `x-auth-methods#password`
  field already gets. Previously the schema toggle applied successfully but
  /login and /register kept offering and accepting passkeys.

  Definition time is the only enforcement point, matching every other flow
  rule: a flow pins its schema revision, and repinning re-validates, so a
  validated flow's verdict cannot change at runtime. Flows applied before this
  rule keep working as applied and surface the violation on their next
  plan/apply.

- [#499](https://github.com/zitadel/nextgen/pull/499) [`1f2dcf6`](https://github.com/zitadel/nextgen/commit/1f2dcf647cc4d3b96275b4dbc17d0f5e2a060b9b) Thanks [@fforootd](https://github.com/fforootd)! - `plan` and `apply` now validate flow definitions against the same rules the
  server enforces — before any mutation. A flow missing an invariant (e.g. a
  login entry step without `user_not_found -> register` while `register` is a
  wired purpose) fails at plan time with the server's exact wording instead of
  half-applied after the schema already revised. Errors aggregate across flows
  (`--json` carries structured `details.issues`); product guidance surfaces as
  non-blocking `# warning:` lines in the plan. The validator ships as
  `@zitadel/config/validate`. Escape hatch: set `ZITADEL_SKIP_FLOW_VALIDATION`
  to skip the pre-flight if it ever disagrees with your server version.

- [#502](https://github.com/zitadel/nextgen/pull/502) [`bdf2906`](https://github.com/zitadel/nextgen/commit/bdf29064ab783f1d14ea554f3512bf243e86d3b5) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded projects now explain their own next step. `zitadel setup` writes
  an `AGENTS.md` guidance section for AI agents and an "Authentication
  (Zitadel)" section into the app README (marker-fenced — existing content is
  never clobbered), copies the flow/schema dialect meta-schemas into
  `.zitadel/meta/`, and scaffolds flow files with
  `"$schema": "../meta/flow-definition.json"` so editors validate and
  autocomplete flow edits offline. The `$schema` pointer is local-only: sync
  ignores it and write-back preserves it. `ZitadelLogin` wrappers gain typed
  `locales`/`lang` props for labelling custom flow steps (see the new
  "Customize copy" docs page).

  `zitadel eject` removes what setup wrote: the marker-fenced guidance section
  is stripped from `README.md`/`AGENTS.md` (content outside the markers is
  untouched), and a file is deleted only when nothing but the scaffold-created
  header would remain — no stale golden path survives pointing at deleted
  `.zitadel/` files.

  Every SDK wrapper now forwards `locales`/`lang` to the widget (previously
  only React did; Solid/Qwik/Svelte accepted and discarded them, Vue/Angular
  did not expose them). The flow dialect meta-schema (`@zitadel/server`
  embeds it; `@zitadel/config` ships the committed copy) marks a transition's
  `action` as nullable, matching the OpenAPI contract — editors no longer
  flag `"action": null`.

- [#500](https://github.com/zitadel/nextgen/pull/500) [`69b6b6a`](https://github.com/zitadel/nextgen/commit/69b6b6a0fa934cbbd81deba46192b3b1346612a8) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now asks "How should users sign in?" and scaffolds the
  matching schema+flow preset: `password-first` (today's default) or
  `passkey-first` (a one-tap passkey on the login entry step with an
  email → password fallback path, passkey-primary registration, and email
  kept required so the fallback always works). Non-interactive and scripted
  runs use `--preset`; the choice is recorded in `zitadel.json`. Presets are
  named bundles under `@zitadel/config` (the mechanism behind app-type
  selection, [#448](https://github.com/zitadel/nextgen/issues/448)) and are hygiene-tested: every bundle must pass the flow
  validator and resolve every text key in every builtin locale.
- Updated dependencies [[`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87), [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19)]:
  - @zitadel/api@0.1.0-alpha.16

## 0.1.0-alpha.15

### Patch Changes

- [#485](https://github.com/zitadel/nextgen/pull/485) [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e) Thanks [@fforootd](https://github.com/fforootd)! - `apply` now re-pins flows to a freshly published schema revision in the same
  run: the CLI rewrites `user_schema` in every local flow file pinned to the
  superseded revision (lockfile-style, announced by `plan` and reported in the
  output) and the flow update carries the new id — editing a schema and using
  the new field in a flow no longer fails validation or needs a second apply.
  Interrupted runs recover via a `previousId` marker in `.zitadel/state.json`.

- [#482](https://github.com/zitadel/nextgen/pull/482) [`f52841d`](https://github.com/zitadel/nextgen/commit/f52841df9c1d5da857c2ff48d50a894c66fbcb5b) Thanks [@vitorbari](https://github.com/vitorbari)! - Improve the generated `.zitadel/schemas/README.md` guidance for editing user schemas and matching login flows.

- [#485](https://github.com/zitadel/nextgen/pull/485) [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e) Thanks [@fforootd](https://github.com/fforootd)! - Make `plan` diffs trustworthy and keep local config in lockstep with live
  state. `@zitadel/config/normalize` is the shared canonical-form normalizer
  (drops the server's empty `audience` echo and spelled-out `x-*` meta-schema
  property defaults); the sync engine hashes and diffs in normalized form
  (with a legacy-hash fallback so existing state files don't read as edits),
  and setup/apply write the server's canonical body back to the local file —
  reported in human and `--json` output — so a one-field edit renders as a
  one-field diff and applying can no longer silently strip live settings.
  The api-mock now mirrors the server's unconditional `audience` echo.

- [#485](https://github.com/zitadel/nextgen/pull/485) [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e) Thanks [@fforootd](https://github.com/fforootd)! - Surface the customize loop after setup: the "Zitadel is ready" next steps now
  point at the editable `.zitadel/schemas/` and `.zitadel/flows/` files and the
  `plan`/`apply` commands, and the scaffolded READMEs are restructured
  workflow-first (mental model → example → making changes → common changes).
- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.15

## 0.1.0-alpha.14

### Minor Changes

- [#341](https://github.com/zitadel/nextgen/pull/341) [`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007) Thanks [@fforootd](https://github.com/fforootd)! - Scaffold editable schema and flow config from shared local defaults, add project default seeding control, and seed sync state so plan is idempotent immediately after setup.

### Patch Changes

- Updated dependencies [[`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007)]:
  - @zitadel/api@0.1.0-alpha.14
