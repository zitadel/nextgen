# @zitadel/server

## 0.12.0

### Minor Changes

- [#4131](https://github.com/zitadel/nextgen/pull/4131) [`e36e817`](https://github.com/zitadel/nextgen/commit/e36e817581ce49b6bcb7d9ab6ff13554a15267e7) - A signed-in user can add a passkey to their own account with `createMyPasskeyRegistration` and `completeMyPasskeyRegistration`, after verifying with one of their passkeys, or with their password when they have none. The `Origin` header is required, and a user whose schema does not enable passkeys is refused with `user.passkeys_not_enabled`.

- [#4085](https://github.com/zitadel/nextgen/pull/4085) [`601256b`](https://github.com/zitadel/nextgen/commit/601256bace08fa7a7f441f8902696c4b36ed7a19) - Adds `provideZitadel()`, which registers the project once in `app.config.ts`, so widgets and hooks read it without a `project` input. `configureZitadel` and the `project` input keep working.

- [`4d6a8d3`](https://github.com/zitadel/nextgen/commit/4d6a8d3ba588d743bc8b6d049fa836ea15f5c62e) - Finishes renaming identity providers to connections. `publishConnection` takes its document under `connection` instead of `idp`, and a release bundle lists connections under `connections` instead of `idps`, as does the Terraform `zitadel_release` resource. New connections get `conn_` ids, their revisions `connrev_` and identity links `connlink_`; connections created before keep their `idp_` ids. The events are `connection.created`, `connection.updated` and `connection.identity_link.created`, on entity types `connection` and `identity_link`; the scopes are `connection.read` and `connection.write`; the error codes are `conn.*`, such as `conn.not_found` and `conn.issuer_taken`, the prefix of the ids, as `app.*` is for applications. Delegations name their connection in `connection_id` instead of `idp_id`, also as the filter field, and a delegation a new revision ends is revoked with the reason `connection_revised`. Search answers a connection with the type `connection`. The connection meta-schema is `connection.json`. The CLI keeps connections in `.zitadel/connections/` instead of `.zitadel/idps/`: move an existing project's files there. A release's pointer kind stays `idp`, and `idp_hint` keeps its name, since other OAuth servers use it.

- [#4118](https://github.com/zitadel/nextgen/pull/4118) [`3436717`](https://github.com/zitadel/nextgen/commit/34367179e4b3ed64da9959ef485e9ea8f544bd19) - Renames the API's identity providers to connections, the name the CLI already uses. `/projects/{project_id}/idps` is now `/projects/{project_id}/connections`, with `/connections/query`, `/connections/{connection_id}`, `/connections/{connection_id}/revisions` and `/connections/revisions/{revision_id}`, and the platform's `/platform/idps` is `/platform/connections`. The operations are `publishConnection`, `queryConnections`, `getConnection`, `listConnectionRevisions` and `getConnectionRevision`, with their `Platform` twins, and so are the MCP tools, now in the `connections` tool set. `queryConnections` lists its page under `connections`. The old paths and names are gone, with no aliases.

- [#3769](https://github.com/zitadel/nextgen/pull/3769) [`bb668c6`](https://github.com/zitadel/nextgen/commit/bb668c6e147a2267d01557012565cdb0905a8755) - The API's OpenAPI document lists each operation's errors under the HTTP status code the server answers them with. It leaves out errors an operation can never return and includes every error a deployment or a flow returns. The responses themselves do not change.
  
  **Breaking:** in the Go client (`go.zitadel.com/zitadel/v5`), each documented status of an operation has its own response type, such as `GetProjectNotFound`, holding one variant per error code that status can carry. Statuses every operation shares have shared types, such as `UnauthorizedResponse`. Update type switches to the new types, and read the error from the variant (`res.(*api.GetProjectNotFound).ProjNotFound.Code`) instead of from the response. A status an operation does not document now comes back as the call's `err`, an `*api.ErrorDetailsStatusCode` with the status and the error body, instead of as `res`. The 429 response of getFlowStep and submitFlowStep is now `*FlowTooManyRequestsHeaders` instead of `*TooManyRequestsHeaders`. The `ClientdocInvalid`, `ClientdocNotAdmitted`, `ClientdocUnavailable` and `AuthreqCodeNotIssued` types are gone.

- [#4225](https://github.com/zitadel/nextgen/pull/4225) [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62) - An app can now draw its own login, in any language, and leave the rest to Zitadel. Three new calls from your server do it: `createSignIn` signs a person in with a password or a passkey, `verifySignIn` sends a further proof such as the second factor, and `createSignUp` creates the account and signs its owner in. Each answer says whether the person is signed in and what they can do next, so requiring a second factor later needs no change in your app. No stored login flow is needed. See [Sign in](https://preview.zitadel.com/docs/reference/api/sign-in).
  
  The sign-up policy has a new setting `open`: `false` refuses every sign-up, also one through a login flow or a provider such as Google. Its `challenge` also takes `turnstile`, your own Cloudflare Turnstile widget, which `createSignUp` checks with the secret key in the project's secret variable `TURNSTILE_SECRET_KEY`. A release that has both `turnstile` and a flow that signs people up is refused, because a flow cannot show the widget.
  
  When a project has no login flow and had none before, `zitadel deploy` no longer warns that its users cannot sign in. It still does for the users of a user schema that the release leaves out, because no login can sign them in.

- [#4280](https://github.com/zitadel/nextgen/pull/4280) [`fe01afc`](https://github.com/zitadel/nextgen/commit/fe01afc894aa9c41f91989742934d672a65edf04) - `createSession` and the authentication attempt operations (`/auth_attempts`, their challenges and their handoff) take only the project secret, as documented, and no longer find an attempt that a login flow opened.
  
  **Breaking:** These operations answer the publishable key with `401 auth.unauthorized`. Call them from your server with the project secret. `POST /sessions/exchange` still takes either key, and `zitadel start` still signs you in to a local server.

- [#3814](https://github.com/zitadel/nextgen/pull/3814) [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da) - `POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enforced`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. A sign-in now evaluates `authentication`: with `"mfa_enforced": true` it completes only with a password and a passkey, or with a passkey that verified the user. Otherwise a login flow stays on its step with `error.unmet_authentication_requirements`, which `<zitadel-login>` shows as a text, and `createAuthAttemptHandoff` returns `409` with `att.unmet_authentication_requirements`, also for an attempt that steps up a session. Such an authentication attempt lists in `required_factors` the methods that would complete it. A sign-in follows the policy of the release it started under. A session answers an authorization request without a sign-in only when its checks meet the `authentication` policy of the release that serves the request. Otherwise the user gets the sign-in step and no code is issued, a `prompt=none` request gets `error=login_required`, the server does not end the session, and it records a `policy.evaluate.denied` event with the operation `auth.attempt.hand_off`. A token refresh and a session read do not evaluate `authentication` yet, and no enrollment evaluates `factor_enrollment`, so its settings have no effect. `POST /policies/evaluate` and `zitadel policy test` accept the `authentication` policy: a request or a case in `.zitadel/policies/authentication.test.json` names an `operation` and states the completed checks in `facts.completed_factors`, and with `"mfa_enforced": true` it is refused with the violation `mfa` unless the checks prove two factor types. A refusal for `auth.attempt.hand_off` also has the `code` `att.unmet_authentication_requirements` when the checks hold a password, a passkey or an external sign-in. With `"mfa_enforced": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.

- [#3743](https://github.com/zitadel/nextgen/pull/3743) [`8ab4253`](https://github.com/zitadel/nextgen/commit/8ab42533df8ec3e2032dfbb0e5f6a346ef1c8a38) - The events API records what it missed before. Disconnecting one app writes `auth.token.revoked` with the reason `app_disconnected`. Deleting a user records the end of their sessions, tokens and team memberships, and deactivating a team records each membership it removed and each user it deactivated (`user.deactivated`). Creating a user into a team and a person's personal team write `team.membership.updated`. Schemas a create by URL fetches write `schema.created`. Claim lifecycle writes `claim.challenge_created` when a project claim starts and `claim.completed` (with `team_id`) when it finishes, beside the owning-team `authz.granted`. Also new: `auth.consent.granted` when a person consents to an app, and `auth.request.refused` when a sign-in ends without a code. `user.updated` names the new `schema_id` when a user moves to another schema, and the OAuth endpoints now write `request.api` (including back-channel JWKS, client IP, and the authenticated client ID). SessionService create and exchange emit `session.established` / `auth.token.issued` / `auth.token.revoked`; a login-flow shell uses `InsertSession` with no Path B until exchange. Bootstrap writes Path B events through `audit.EmitSystem`. Claim window and invitation redemption `request.api` events land in the target project. Token and refresh revoke no longer write phantom or duplicate `auth.token.revoked` events.

- [#4126](https://github.com/zitadel/nextgen/pull/4126) [`100800e`](https://github.com/zitadel/nextgen/commit/100800e02e7d9021dff1376f8a79a8cf196b82cc) - The console, the API reference, the server's error messages and the CLI call identity providers connections throughout. The console's Connections tab lives at `/authentication?tab=connections` and a connection's page at `/authentication/connections/<id>`. The CLI's `--json` refusal reasons are `connection-*` instead of `idp-*`, and `@zitadel/config` exports `connectionConfigSchema`, `CONNECTION_DEFAULTS` and `normalizeConnectionBody` instead of their `idp` names.

- [#3698](https://github.com/zitadel/nextgen/pull/3698) [`c350e51`](https://github.com/zitadel/nextgen/commit/c350e519ccd72b2a3f4fe4c1442d9b6fea54e766) - Opening a team in the console swaps the sidebar for the team's own list, Users and Team settings, under a heading that leads back to Teams. A team opens on Users, and its name is changed on Team settings. Users replaces the Members tab: its Members and Owned tabs list the team's members and the users whose lifecycle the team owns. Each row shows who owns the user's lifecycle: this team, another team, or the user themselves. Add user creates a user in the list on screen: as a member of that team, or on Owned as a user whose lifecycle the team owns. On Members, Add user opens a menu to add an existing user of the project or create a new one, and a row's menu removes a member after a confirmation that their account stays active. On the Users list, a row's menu has Add to team, which adds that user to a team picked from the project's active teams.

- [#4305](https://github.com/zitadel/nextgen/pull/4305) [`e780be6`](https://github.com/zitadel/nextgen/commit/e780be6dcd24c6b00463c024a64918dc0fe55e84) - A project can be deleted with [`deleteProject`](https://preview.zitadel.com/docs/reference/api/projects), by its admin or with its project secret. It answers `202`: the project, its secrets and its tokens stop working at once, and its data is removed in the background. This cannot be undone. A person's token needs the new `project.delete` scope. Event sinks receive `project.deleted`.

- [#4235](https://github.com/zitadel/nextgen/pull/4235) [`7d77c0c`](https://github.com/zitadel/nextgen/commit/7d77c0c29f9154de90352ea1d28da44f264233cb) - An OAuth client that sends DPoP proofs ([RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)) gets tokens bound to its key, which the token endpoint, the API and the MCP endpoint refuse from anyone else. An identity assertion that its issuer bound to a key is taken only with a proof of that key. See [Bind tokens to a client's key](https://preview.zitadel.com/docs/guides/enable-oauth#bind-tokens-to-a-clients-key).

- [#4275](https://github.com/zitadel/nextgen/pull/4275) [`58f8d2a`](https://github.com/zitadel/nextgen/commit/58f8d2a39c8a24d3ed53b98957eb230353741569) - A sink of the event export (`events.export`) that takes longer than 30 seconds for a page of events is not sent the same events over and over. Shutdown ends the running delivery instead of waiting for every project.
  
  **Breaking:** the export no longer follows a webhook sink's redirect. A 301, 302 or 303 used to lose the event, and counted as delivered. If your sink answers with any redirect, 307 and 308 included, set its `url` to the address it redirects to: until then it gets no events, and the server logs `event shipper: deliver failed` with the status.

- [#4322](https://github.com/zitadel/nextgen/pull/4322) [`e677c89`](https://github.com/zitadel/nextgen/commit/e677c89e04af389a2d23d83b80516f4aa3f84522) - The server's log lines keep all their fields at the top level, so Google Cloud Error Reporting now also finds the errors logged by services and by `migrate`.
  
  **Breaking:** Update saved log queries, alerts and dashboards. Fields that were nested under `svc` or `runtime` are now at the top level: `svc.service_name` is `service_name`, and `svc.error` is `error`. The `source` of a "runtime resolved" line is now `resolved_by`.

- [#3972](https://github.com/zitadel/nextgen/pull/3972) [`df0ca02`](https://github.com/zitadel/nextgen/commit/df0ca02bde1e3566a1b194742592fc55e93b4317) - Cross App Access (ID-JAG) is now an `id_jag` block that any identity provider connection may carry, instead of the protocol `id_jag`. A company's Okta can sign people in over `oidc` and trust its ID-JAGs on the same connection. A connection that only trusts an issuer, such as a Claude organization's, has no `protocol` and signs nobody in: publish it with `slug`, `display_name` and `id_jag`, and leave `protocol` out. `protocol` is optional, `oidc` is its only value, and it stays fixed for the life of a connection, absent included. A revision may add or drop the `id_jag` block, and its `issuer` stays fixed while the block stays. A revision revokes the delegations granted on a connection's assertions only when it changes or drops the `id_jag` block, not when it changes only the sign-in settings. Stored connections of protocol `id_jag` lose the `protocol` field when the server migrates. `zitadel connection create` no longer requires `--protocol`.

- [#3963](https://github.com/zitadel/nextgen/pull/3963) [`0a2b045`](https://github.com/zitadel/nextgen/commit/0a2b045bf807f04e46183acbe248d3b7367a88a0) - A connection can have protocol `id_jag`: it trusts an issuer of identity assertions (ID-JAG), such as a Claude organization's, for the project's users at its email domains (`id_jag.issuer`, `id_jag.domains`, `id_jag.enabled`). Publish it with `publishConnection`. It signs nobody in, so a release refuses a user schema or flow that names it. Its issuer is fixed, a project trusts an issuer on one connection at most (`409 conn.issuer_taken`), and every new revision revokes the delegations granted on it.
  
  A delegation records one client's authority to act for one user. `queryDelegations` (`POST /delegations/query`), `getDelegation` and `revokeDelegation` let a project admin find and end them, with the new scopes `delegation.read` and `delegation.delete`. The new `authz` event category carries `authz.delegation.created` and `authz.delegation.revoked`. The platform's token endpoint answers the JWT bearer grant with an ID-JAG: when the platform project has an `id_jag` connection for a Claude organization, its people reach Zitadel's MCP endpoint from Claude without signing in, read-only and within their own roles. Each grant records an `id_jag` delegation ([guide](https://preview.zitadel.com/docs/guides/claude-connection)).
  
  The CLI gains `zitadel delegation list`, `get` and `revoke`.

- [#3673](https://github.com/zitadel/nextgen/pull/3673) [`21f4f57`](https://github.com/zitadel/nextgen/commit/21f4f57c8d9981bd53abac14913acae0898fceb2) - Master keys are now AES-256 keys (a symmetric JSON Web Key, `{"kty":"oct",...}`) that wrap project keys with `A256KW`, which a quantum computer does not break. A server that generates its own key writes `master-keys/master-key.jwk` instead of an RSA `master-key.pem`. RSA master keys keep working, so an existing deployment starts and decrypts as before, but the server logs a warning while an RSA key is the one that encrypts. To move, configure an AES-256 key with `use_for_encryption: true` and keep the RSA key for decryption until the background re-wrap has run (see "Rotating from an RSA master key" in the encryption keys guide). Rotate to AES only once you no longer need to roll back to an earlier version, which cannot read AES-wrapped keys.

- [`7f382b6`](https://github.com/zitadel/nextgen/commit/7f382b64e6f4b17eb1f50837f54d4597c41a8977) - The MCP endpoint serves `zitadel-add-login`, which takes an agent through adding sign-up and sign-in to an app: it asks the user how their users sign in, creates the project with `zitadel project create` so the secret stays in files and never reaches the agent, wires the app with the framework's SDK skill, deploys the login configuration and hands over the claim link.

- [#4292](https://github.com/zitadel/nextgen/pull/4292) [`a385883`](https://github.com/zitadel/nextgen/commit/a3858830e278a1826613943b50d328e8d5f4c51c) - The MCP endpoint asks you before an agent gives somebody access: a role assignment, a role on a team, a team membership, an invitation, a project claim or a published sign-in connection. A client that can't ask its user sends the call as before. A question is at most 2,000 bytes, or 8,000 for a deployment, a connection and a personal access token, and a call with longer arguments is refused, so you can read all of it. A client that says it can't ask its user now gets a refusal that says so when it deletes or deploys. Tools that read no longer carry `openWorldHint: false`, because their answers can hold text that your users wrote.
  
  **Breaking:** an MCP client that declares `elicitation` but runs with nobody to answer no longer gets these calls sent unless it answers the question with a yes. Leave `elicitation` out of the capabilities such a client declares, or call the API directly.

- [#4271](https://github.com/zitadel/nextgen/pull/4271) [`ab6bc93`](https://github.com/zitadel/nextgen/commit/ab6bc93f1fd30110b455ef7ac6dffe18b1f7fa6f) - The MCP endpoint takes one JSON-RPC message per request, whatever protocol revision the client speaks. The question before a call that deletes, revokes, rolls back or deploys shows every argument in full, except that a deployment's long message is shortened, and a call too long to show is refused. A fault while a tool call is handled is answered with an error on that call.
  
  **Breaking:** a client on MCP revision 2025-03-26 or earlier that sends several messages in one request (a batch) is answered with 400. Send each message in a request of its own; MCP removed batches in revision 2025-06-18.

- [#3954](https://github.com/zitadel/nextgen/pull/3954) [`2aeee35`](https://github.com/zitadel/nextgen/commit/2aeee35ba92d22a83c44f96004c11c9e92ee9fdc) - The MCP endpoint serves each SDK's skill (`zitadel-sdk-next`, `zitadel-sdk-nuxt`, `zitadel-sdk-react` and the other frameworks) beside `zitadel-project`, so an agent connected to Zitadel learns how to add sign-in to an app from the server it talks to. The server's instructions point to them.

- [#4051](https://github.com/zitadel/nextgen/pull/4051) [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783) - A signed-in person removes one of their passkeys with `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` (`deleteMyPasskey`), proven by an auth attempt that verifies another of their passkeys (`auth_attempt_id`) or by a sign-in in the last 15 minutes. Their only passkey cannot be removed (`att.unmet_authentication_requirements`), and the removal ends their other sessions, their sign-ins in progress and their personal access tokens.
  
  An administrator removes a passkey of a user with `DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}` (`deleteUserPasskey`, scope `user.write`). It may be the last passkey. On the platform project it takes a platform admin's own console session, signed in within the last 15 minutes, and a token is refused. The removal ends all of the user's sessions, their sign-ins in progress and their personal access tokens. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).

- [#4319](https://github.com/zitadel/nextgen/pull/4319) [`2a41d17`](https://github.com/zitadel/nextgen/commit/2a41d1779104d93e411901ff957f06762bab99ca) - A sign-in step now leaves out a provider's `template` when its connection has none, instead of sending an empty string. `<zitadel-login>` still shows such a provider as a text-only button.
  
  **Breaking:** `template` is optional on each entry of a flow step's `sso_providers`. A client that reads it must handle its absence; in the Go client it is an `OptString`.

- [#4242](https://github.com/zitadel/nextgen/pull/4242) [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8) - A user who signed in only at an external provider can now add a passkey in a login flow only when the provider reports, in `auth_time`, that the user authenticated during that sign-in. Otherwise `<zitadel-login>` sends the user to the provider again with `max_age=0`, and shows the passkey step again after the return. See https://preview.zitadel.com/docs/guides/social-sign-in#add-a-passkey-after-a-provider-sign-in.
  
  **Breaking:** a user of a provider that returns no `auth_time` can no longer add a passkey after a provider-only sign-in. The step returns `error.unmet_authentication_requirements`, and the event `auth.factor.passkey.enrollment_refused` has the reason `external_sign_in_not_recent`. `submitFlowStep` accepts `return_target` on any action, and a client that drives flows itself sends it with `passkey_register` to get the `sso-redirect` step.

- [#4139](https://github.com/zitadel/nextgen/pull/4139) [`e7a6f9f`](https://github.com/zitadel/nextgen/commit/e7a6f9f9b7fe9e3421806e28bcfafec65c8a9d81) - A user who already has a passkey can now add another one in a [login flow](https://preview.zitadel.com/docs/guides/edit-login-flow) only after signing in with a passkey that verified the user in that flow: a password, an external sign-in or a passkey without user verification is no longer enough. Until then the step does not offer `passkey_register`, and submitting it anyway returns the step with `error.unmet_authentication_requirements` and writes the event `auth.factor.passkey.enrollment_refused`. With `mfa_enforced: true`, a passkey registration requires user verification when the user schema does not enable `password`.

- [#4061](https://github.com/zitadel/nextgen/pull/4061) [`44877ec`](https://github.com/zitadel/nextgen/commit/44877ec9cc113452683562c80cee5535d75ec426) - A passkey created in a flow that collected no identifier, such as after the user signed in with a provider or with a passkey they already have, is now labeled with the user's identifier (the property the user schema marks with `x-identifier`) instead of "Passkey account".

- [#3951](https://github.com/zitadel/nextgen/pull/3951) [`78f6777`](https://github.com/zitadel/nextgen/commit/78f6777147f381f9c8bae7027fb33c18bd5eea28) - When the release a sign-in started under sets `mfa_enforced: true` in its `authentication` policy, a passkey sign-in now asks the authenticator to verify the user. It is `required` when the user schema is known, from the login flow or from the identified user, and does not enable `password`. Otherwise it is at least `preferred`, and the response of `createAuthAttemptChallenge` shows the value used.

- [#4282](https://github.com/zitadel/nextgen/pull/4282) [`ba1fd27`](https://github.com/zitadel/nextgen/commit/ba1fd27824676e1800b29f05ab843bf3e096f270) - Each limit under `password_hasher.limits` has its own setting and default, such as `bcrypt.max_cost`, so a server that changes one keeps the others.
  
  **Breaking:** The default limits on password hashing are lower: 4 passes over 128 MiB with 16 threads for argon2, cost 14 for bcrypt, cost 17 for scrypt, 1,500,000 rounds for PBKDF2, 656,000 for SHA-2 and 2^20 for phpass. A password whose stored hash is above them no longer signs in until it is reset, a project whose method is above them cannot set passwords until `updateProject` changes the method, and a server whose own method is above them does not start. A password of more than 256 bytes no longer signs in either.
  
  **Upgrading a server:** To keep a dearer method, raise its limit when you upgrade. The names of the limits have underscores now, such as `max_cost` for `maxcost` and `NEXTGEN_PASSWORD_HASHER_LIMITS_BCRYPT_MAX_COST`, and the old ones are ignored.

- [#4112](https://github.com/zitadel/nextgen/pull/4112) [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67) - The password state a person reads (`getMyPasswordState`) and an administrator reads (`getUserPasswordState`) answers `enabled`, which says whether password sign-in is on, as the project's newest primary deployment turns it on. A UI hides its password section when it is `false`. A project with no primary deployment, or whose newest primary deployment has a revoked or missing release, reads it as `true`.

- [#3998](https://github.com/zitadel/nextgen/pull/3998) [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67) - Database query spans now carry `server.address` and `server.port` of the Postgres host, so tracing backends can tell apart databases of the same name on different clusters.

- [#4010](https://github.com/zitadel/nextgen/pull/4010) [`9f4c404`](https://github.com/zitadel/nextgen/commit/9f4c404bd1c5b5b2266f6e4bf8a93b72cd2dbf59) - **Breaking:** the platform operator is called the platform admin everywhere (ADR 099 §6 step 3). The refusal reason `operators_only` is now `platform_admins_only`, and the authorization path in event metadata (`metadata.authorization.path`) is `platform_admin` instead of `platform_operator`; a migration renames it in stored events. The configuration key `platform.operators` keeps its name until configuration stops granting platform admins (ADR 098). A server still on the old version during a rolling deploy writes the old path until it is replaced, and clients on the new version refuse that value.

- [#4011](https://github.com/zitadel/nextgen/pull/4011) [`dfb0960`](https://github.com/zitadel/nextgen/commit/dfb096035cb13607f34692b61d9b453ef58fbd61) - **Breaking:** platform admins are managed through the API (ADR 098 §3). `GET /platform/admins` lists them, the root account first, for a platform admin (scope `platform.read`). `POST /platform/admins` makes an active user of the platform project one, and `DELETE /platform/admins/{user_id}` ends it; configuration's platform admins, the root account's included, stay configuration's (`409 platform.admin_from_configuration`). Both writes take only the person's own console session, signed in within the last 15 minutes and after their password was last set: a token answers `401`, an older sign-in `403 auth.sign_in_required`. A platform admin now needs that same session to set a platform-project user's password or change their identifier, their own included; `setUserPassword` takes the console session cookie for it. A token issued on an identity assertion never holds `platform.read`.

- [#4014](https://github.com/zitadel/nextgen/pull/4014) [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b) - The platform is never a project that a client names. `@zitadel/api` and the Go client now have the platform's operations as methods of their own, such as `queryPlatformUsers` beside `queryUsers` and `getMyPlatformUser` for the person signed in. Each operation records the project operation it stands for (`platformOf`). The console's screens for the platform are the root's, at `/users` and `/teams` with no `?project=`. A customer's project is always named, as in `/users?project=proj_…`. `zitadel api` calls the platform's own operations as you. `search` still takes the folder's project secret and searches that project. The CLI manages the platform's teams with `zitadel platform team member add|rm` and `zitadel platform team role get|set|rm`.
  
  **Breaking:** `PLATFORM_PROJECT_ID` and `platformPath` (`@zitadel/api/runtime/platform`) are removed. In Go, `api.PlatformProjectID` and `api.PlatformClient` are removed. Call the platform's own method instead, such as `getMyPlatformUser`. `GET /platform/users/me/projects` no longer takes `exclude_platform`, because it never lists the platform. `zitadel api getMyUser` and the other operations that read a project's own signed-in user are refused for you, with a hint to the platform's own operation, such as `getMyPlatformUser`. Response bodies still carry the platform's id where a resource names its project.

- [#4009](https://github.com/zitadel/nextgen/pull/4009) [`5a026f5`](https://github.com/zitadel/nextgen/commit/5a026f55752594bc74f802e19b7c1c27bcfdd548) - **Breaking:** the platform project has no roles of its own (ADR 099 §3). Nobody is given `admin`, `editor` or `viewer` on it and no team holds it: its admins are exactly the platform admins. Where a deployment names no platform admin, the platform project's admins no longer stand in for one; refusals that only a platform admin passes say to name one in `platform.root_user_id` or `platform.operators`. The platform project's secret holds no admin role, and a migration revokes the role assignments an older server wrote on the platform project. A server with a platform project and no platform admins logs a warning at start. Giving a role on the platform project, or inviting to it, answers `400`. New: `GET`, `PUT` and `DELETE /platform/teams/{team_id}/memberships/{user_id}/role` (`getPlatformTeamRole`, `setPlatformTeamRole`, `deletePlatformTeamRole`) read, set and take away a member's role on one of the platform's teams (`admin`, `editor` or `viewer`), with the new `team_membership.write` scope. A team of a customer project is one of that project's tenants and holds no team roles, so the path has no `/projects/{project_id}/...` twin, a bootstrap user file makes its user the admin only of a platform team, and a migration revokes the team roles an older server gave on a customer project's team; only an active member who is an active user holds one (`404 team.member_not_found`, `409 team.user_not_active`), changes for one member take turns, and the last active admin of a team that holds a project keeps `admin` until another member holds it (`409 proj.last_owner`).

- [#4006](https://github.com/zitadel/nextgen/pull/4006) [`1201d72`](https://github.com/zitadel/nextgen/commit/1201d7259ad3e5e44bb2fec50ea4df20cf5e2f96) - A person signed in to the platform can now create teams there without a role in the platform project, and becomes each one's first member and team admin. Team admins and platform admins rename the team, add and remove its members, and deactivate it (with a token that has `team.delete`); other members read it. Nobody but an operator takes a user out of the personal team they got at sign-up or deactivates it, and team names of the form personal teams get are refused.

- [#3713](https://github.com/zitadel/nextgen/pull/3713) [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a) - A policy is now named after what it configures: `password`, `sign_up` and `client_admission`.
  
  **Breaking:** the key `operation` of a policy is now `policy`, and its values changed: `auth.factor.password.set` is `password`, `user.create` is `sign_up` and `auth.client.admit` is `client_admission`. This applies to the files under `.zitadel/policies/` and their test files, to the bodies and responses of `/policies` and `/policies/evaluate`, to the `policy` query parameter of `GET /policies` (was `operation`), to `bundle.policies` of a release build, to the handle of a release's policy pointer and to the payload of `policy.created` and `policy.updated`. The events API and an export sink get a `policy.created` or `policy.updated` event that was stored before the upgrade with `policy` too. The `policy.evaluate.denied` and `policy.evaluate.allowed` events keep `operation`. In the CLI, `policy get` and `policy test` take the policy name, `policy list` filters with `--filter policy=<name>`, and the `--json` result of `policy test` lists `policies[]`, each with `name`, in place of `operations[]` with `operation`.
  
  **Upgrading a project:** rename `.zitadel/policies/auth.factor.password.set.json` to `password.json` and `user.create.json` to `sign_up.json` (and `auth.client.admit.json` to `client_admission.json`), rename their `.test.json` files the same way, and in each file replace `"operation": "…"` with `"policy": "<name>"`. The server migrates stored policies and releases itself.

- [#4002](https://github.com/zitadel/nextgen/pull/4002) [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63) - Every API operation inside a project now names that project in its path, such as `GET /api/v1/projects/{project_id}/users/{user_id}`, and the platform's own users, teams, sessions and sign-in live under `/api/v1/platform/…`. A call that names no project no longer falls back to the platform: the `zitadel` CLI and the MCP server ask for a project instead.
  
  **Breaking:** the old paths, and `project_id` in request bodies and query strings, stop answering. Upgrade the server, `@zitadel/api`, the SDKs, `<zitadel-login>` and the `zitadel` CLI together; apps on an older SDK cannot sign in to an upgraded server until they move to this release. A project secret on another project's path is now refused with `403 auth.project_mismatch` instead of `404`. In the CLI, `zitadel project get`, `list` and `update` act as you and no longer take `--env`, `--env-file` or `--project`; use a `zitadel platform …` command to act on the platform.
  
  **Breaking (SDKs):** `useMyProjects` (React, Next.js, Vue, Nuxt, Solid, SolidStart, Svelte, SvelteKit, Qwik, Qwik City, TanStack Start) and `injectMyProjects` (Angular) are removed, and so is `projects()` on the server's `getMe()`. The projects a person can act on are a platform account's, answered at `/platform/users/me/projects`; an app's session belongs to its own project and was refused there. Drop the hook; an app that lists a platform person's projects calls the `@zitadel/api` client's `listMyProjects` with a platform session.

- [#4269](https://github.com/zitadel/nextgen/pull/4269) [`4a8e2b8`](https://github.com/zitadel/nextgen/commit/4a8e2b880cab487a5cce5902029ef3b55eabfb65) - A project now has a link target, the login page that a link opens when the server creates the link outside a browser request. Set it with `link_target` on [`createProject` or `updateProject`](https://preview.zitadel.com/docs/reference/api/projects), or with [`zitadel project create --link-target`](https://preview.zitadel.com/docs/reference/cli/project/create) or [`zitadel project update`](https://preview.zitadel.com/docs/reference/cli/project/update); a project read and `zitadel project get` return it. A project has no link target until one is set, and no link uses it yet. Removing a primary origin that the link target uses now fails with `origin.used_by_link_target` (`E_CONFLICT` in the CLI): change or remove the link target first.

- [#4051](https://github.com/zitadel/nextgen/pull/4051) [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783) - A signed-in person renames one of their passkeys with `PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}` (`updateMyPasskey`), and no recent sign-in is needed. The answer is the renamed passkey, with its ID, name and times. `GET /projects/{project_id}/users/me/passkeys` and the admin `GET /projects/{project_id}/users/{user_id}/passkeys` also carry `last_used_at`, the time each passkey last signed the person in. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
  
  **Breaking:** in the Go client, the items of a passkey list are now `UserPasskey`, not `ListUserPasskeysResponsePasskeysItem`; rename the type where you use it.

- [#4276](https://github.com/zitadel/nextgen/pull/4276) [`5bada8f`](https://github.com/zitadel/nextgen/commit/5bada8fe9886bc4a70e6bd49f9c0380b2439c137) - A `request.api` event whose caller belongs to another project now carries the project the request named in `metadata.target_project_id`. This shows which project a platform admin, or a user of the Console, opened or changed. A search over several projects names none.

- [#4130](https://github.com/zitadel/nextgen/pull/4130) [`bc66e4d`](https://github.com/zitadel/nextgen/commit/bc66e4d81d6db23845516a3986475e429301890c) - A signed-in person can sign out another of their devices with `DELETE /sessions/{session_id}` on their session cookie. `GET /users/me/sessions` lists the IDs, and the session the browser is on is still ended with `DELETE /sessions/me`, which also clears the cookie. An admin of a project can end the sessions of its users the same way.

- [#3999](https://github.com/zitadel/nextgen/pull/3999) [`aa5bbd9`](https://github.com/zitadel/nextgen/commit/aa5bbd9119fe58d3d05168fe4f3cdbe8252dc447) - Who may work on a project now reads as members and roles. A project's [members](https://preview.zitadel.com/docs/reference/api/projects) are the read-only list of who can act on it; what you add or remove is a [role assignment](https://preview.zitadel.com/docs/reference/api/role-assignments). The console's Members page, `zitadel role-assignment` and the API all use these words.
  
  **Breaking:** grants are now role assignments everywhere. The paths are `/role_assignments`, `/role_assignments/query` and `/role_assignments/{role_assignment_id}`, the operations `createRoleAssignment`, `getRoleAssignment`, `queryRoleAssignments` and `deleteRoleAssignment`, the list key `role_assignments`, the error codes `role_assignment.*` and the scopes `role_assignment.create`, `.read` and `.delete`. The `relation` field is now `role` on role assignments, members (and their `role` filter), invitations, their events and the `inv.already_member` error details, and a member's source says `role_assignment` with a `role_assignment_id`. The events are `role_assignment.created` and `role_assignment.deleted` in place of `authz.granted` and `authz.revoked`. The CLI's `zitadel grant` is `zitadel role-assignment`, and `--relation` is `--role` there and on `zitadel invitation create`. The MCP tool set `grants` is `role_assignments`, so a client connected to `/api/v1/mcp/x/grants` connects to `/api/v1/mcp/x/role_assignments` instead. The Terraform resource `zitadel_grant` is `zitadel_role_assignment`, with `role` in place of `relation`.
  
  **Upgrading:** the server's migration renames the stored role assignment events and their payloads, and the scopes that personal access tokens, project secrets, consents, delegations and sign-ins in flight hold. A refresh token keeps its access under the new names when it is next used, so a signed-in CLI or MCP client stays signed in; an access token issued before the upgrade is refused on role assignments until it expires, minutes later. Other stored events, such as issued tokens and API requests, keep the names they were recorded with. Event webhooks and clients that filter by `authz.granted` or `authz.revoked`, call the old paths or read `relation` need the new names.

- [#3976](https://github.com/zitadel/nextgen/pull/3976) [`4efcc3c`](https://github.com/zitadel/nextgen/commit/4efcc3cbde7084354b49175ed676bcb7f2312e3d) - A deployment can name a root account with `platform.root_user_id` (`NEXTGEN_PLATFORM_ROOT_USER_ID`): the last-resort platform admin. Every seeding makes it a platform admin, and only configuration manages it: the API deletes it, edits it or sets its password or passkeys for no one, the root account itself included, and answers `403 user.root_protected`; no sign-in flow enrolls a passkey for it. The seed and every server start fail when the id is not a user of the platform project. The hosted cloud names its bootstrap admin the root account instead of listing it in `NEXTGEN_PLATFORM_OPERATORS`, and its bootstrap document no longer puts that admin in a team. `bootstrapUserDocument` from `@zitadel/config/bootstrap-user` takes `team_id` as optional.

- [#4281](https://github.com/zitadel/nextgen/pull/4281) [`8897724`](https://github.com/zitadel/nextgen/commit/8897724df60eb8755970203a5b3626d1af1bd123) - Publishing a schema stores it only once every document it refers to has been fetched.
  
  **Breaking:** A schema and the documents it refers to may be at most 50 documents and 256 KiB together. Publishing a larger one answers `sch.fetch_too_large`. A larger one that you already use stops working at sign-in, so publish a smaller revision before you upgrade.

- [#4087](https://github.com/zitadel/nextgen/pull/4087) [`ff80c61`](https://github.com/zitadel/nextgen/commit/ff80c61b584eac0a67b049c4df0efcfd26ed821e) - Add `ZitadelSignedIn` and `ZitadelSignedOut` to every framework SDK: show content only while a user is signed in, or only while no user is signed in.
  
  **Breaking:** `@zitadel/sdk-qwik` and `@zitadel/sdk-qwik-router` need Qwik 2.0.0-rc.6 or newer. Upgrade `@qwik.dev/core`, and `@qwik.dev/router` if you use it.

- [#4112](https://github.com/zitadel/nextgen/pull/4112) [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67) - The identity links a person lists (`listMyIdentityLinks`, `GET /projects/{project_id}/users/me/identity_links`) and a user's identity links (`listUserIdentityLinks`) carry `connection_name`, the identity provider's display name such as `Google`, so a person sees the provider instead of its ID. The consents a person lists (`listMyConsents`) carry `client_name`, such as `Support assistant`: the client's name, or the application's when the client has none. Both names come from the revision the project's live release pins, and from the newest revision when the release pins none. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).

- [#4205](https://github.com/zitadel/nextgen/pull/4205) [`d7378fb`](https://github.com/zitadel/nextgen/commit/d7378fb12cd76f760bbfcb96dd78a76de677101f) - With `instrumentation.metric.exporter.type` set to `prometheus`, or to `auto` with `OTEL_METRICS_EXPORTER=prometheus`, the server serves its metrics at `GET /metrics` on the main address. Any other exporter type answers 404 there. A server on `auto` with `OTEL_METRICS_EXPORTER=prometheus` and no `OTEL_EXPORTER_PROMETHEUS_HOST` or `OTEL_EXPORTER_PROMETHEUS_PORT` now serves there, not on `localhost:9464`.

- [#4195](https://github.com/zitadel/nextgen/pull/4195) [`7ed0d5f`](https://github.com/zitadel/nextgen/commit/7ed0d5f5c1d6762c34814a049a486afa08eddb06) - The server can now terminate TLS itself. Set `server.tls.cert_file` and `server.tls.key_file` to serve HTTPS on `server.tls.address`. The certificate reloads when its files change, and `TLS_CERT_FILE` and `TLS_KEY_FILE` work too, and `server.tls.min_version` sets the lowest TLS version. The plain listener stays on unless `server.tls.plain_disabled` is set.

- [#4105](https://github.com/zitadel/nextgen/pull/4105) [`7526705`](https://github.com/zitadel/nextgen/commit/7526705f922a2e060262805a0a296586466caa74) - Adding a passkey in a [login flow](https://preview.zitadel.com/docs/guides/edit-login-flow) started for a signed-in session now needs a password, passkey or external sign-in completed in that flow; before, the session's earlier sign-in was enough. A flow for a session checks the password against the session's user, and a refused enrollment returns its step with `error.unmet_authentication_requirements`.

- [#4113](https://github.com/zitadel/nextgen/pull/4113) [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67) - Adds Sign in with Claude and Sign in with ChatGPT: `zitadel connection add claude` and `zitadel connection add chatgpt` set up the connection. When Claude or ChatGPT asks an authorization request to sign the person in with them (`idp_hint=claude`, or ChatGPT's `target_flow=chatgpt_siwc`), the flow names that provider in `step.sso_hint` and `<zitadel-login>` starts its sign-in once, without a click, so people can sign up from a Claude or ChatGPT connector. `idp_hint` may also name any connection by its slug.

- [#4009](https://github.com/zitadel/nextgen/pull/4009) [`5a026f5`](https://github.com/zitadel/nextgen/commit/5a026f55752594bc74f802e19b7c1c27bcfdd548) - Every team keeps an admin. Taking `admin` from a team's last active admin, by setting their role or removing it, removing them from the team, or deleting the user, while other members stay, now answers `409 team.last_admin`; make another member the team's admin first. The last active member may still leave, and is the only one whose admin role cannot be taken while they stay. A team that holds a project keeps answering `409 proj.last_owner` for the same change. Deactivating a team, which deactivates the users it owns and ends their memberships in other teams, answers `409 team.last_admin` too when it would take another team's last active admin while that team's other members stay. On the platform project, the person whose personal team it is keeps `admin` on it: stepping down, being given a lesser role or having the role taken away answers `403` (refusal `personal_team`) unless a platform admin asks. Deactivating a team that owns users now also revokes the roles those users held on other teams, as it already ended their memberships there.

- [#4021](https://github.com/zitadel/nextgen/pull/4021) [`0b1be7c`](https://github.com/zitadel/nextgen/commit/0b1be7c285deeeaa43c5cb8346b7140f9cc9c84d) - A user's team list (`listUserTeams`, `listMyTeams`) now says which team is the user's personal team (`personal`) and which role they hold on each team (`role`: `admin`, `editor` or `viewer`, absent when they hold none). A user read with `expand: ["teams"]` carries `personal` too. **Breaking for the hosted cloud:** billing now follows team roles (ADR 099). Only a team's active admins see and change its billing (portal, checkout) and make its Stripe customer; an editor, a viewer or a member with no role no longer does. The personal team comes from the server instead of the earliest team the person joined. `role` is reported for any listed membership, pending ones included; a client deciding access should also check `membership_status`.

- [#4008](https://github.com/zitadel/nextgen/pull/4008) [`3c4d0a7`](https://github.com/zitadel/nextgen/commit/3c4d0a7fb8c7a59a306eae39c15a3803afd67432) - **Breaking:** teams get roles of their own (ADR 099). A team's `admin`, `editor` and `viewer` hold that role on every project the team holds, and membership alone gives nothing there: before, every active member of the team that owns a project was its admin. The person who creates a team and the owner of a personal team are its admin. A team's admins add and remove its members, rename and deactivate it beside the admins of its project; removing a member, or deactivating the team, ends the roles held on it. The last active admin of a team that holds a project cannot be removed or deleted (`409 proj.last_owner`). On the platform project, a team that holds a project is changed by its admins and platform admins only (`403 team_admins_only`, which replaces `owning_team_members_only`); an admin of the platform project no longer recovers such a team, and the `owning_team_recovery` authorization path is gone. A person's personal team in the platform project is now the team sign-in made for them, recorded on the team itself, not the first team they joined: a team someone added them to, even as its admin, never holds their projects, and sign-in gives a person who has no personal team one of their own. For now a personal team holds its owner alone: only a platform admin adds anyone else to it or creates a user into it (`403 personal_team`); other teams take members as before. Existing personal teams are found by their owner's grant, older ones by their reserved name at the owner's next sign-in, and keep their projects (an older one renamed since stays an ordinary team, and its owner gets a new personal team); deleting a user makes their personal team an ordinary one; bootstrap users of the platform project get theirs at seeding. `POST /teams/query` lists the teams a caller holds a role on. The platform relation `operator` is now `admin`; a platform viewer or editor is no operator. Existing data is migrated once: active members of a team that holds a project become its admins.

- [#3998](https://github.com/zitadel/nextgen/pull/3998) [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67) - A server behind a proxy that appends to `X-Forwarded-For`, such as a Google load balancer, can now be told how many entries its proxies add with `server.trusted_proxy_hops` (`NEXTGEN_SERVER_TRUSTED_PROXY_HOPS`). The caller's address in sessions and events is then the entry the proxies added, and one a client sent itself is ignored. The default `0` keeps today's behaviour, the first entry. When a client reaches the load balancer through a proxy of its own, such as an SDK's, the address recorded is that proxy's.

- [#4156](https://github.com/zitadel/nextgen/pull/4156) [`04817e8`](https://github.com/zitadel/nextgen/commit/04817e8b96c4c87eb4042205f863e2c58954a5f3) - A signed-in person can now remove one of their own external sign-in links with `DELETE /users/me/identity_links/{identity_link_id}`, and a removal that would leave them with no other way to sign in is refused with `409 user.last_sign_in_method`.

- [#3732](https://github.com/zitadel/nextgen/pull/3732) [`e47c2cc`](https://github.com/zitadel/nextgen/commit/e47c2cc117ff814875b9091d0ade1d53bd3b24be) - `POST /users` takes a new query parameter, `lifecycle_owner_team_id`, which creates the user under that team's lifecycle: the team owns the account, the user is an active member of it, and deactivating the team deactivates the user. Until now every user the API created was self-owned. The team must be active, and a `team_id` beside it must name the same team, or the request answers `400 user.invalid`. In the deployment's platform project only an operator creates such a user; other callers are answered `403 user.permission_denied` with the reason `operators_only`. The `user.created` event carries `lifecycle_owner_team_id` for a user created this way. No operation changes the owner of an existing user.

- [#4086](https://github.com/zitadel/nextgen/pull/4086) [`1da5c12`](https://github.com/zitadel/nextgen/commit/1da5c12ec90e4a7604a896c5ad10d97d7f93863e) - Adds the `zitadel()` app plugin, which registers the project once with `app.use(zitadel({ projectId }))` in `main.ts`, so components and composables read it without a `project` prop. `configureZitadel` and the `project` prop keep working. See the [Vue SDK docs](https://preview.zitadel.com/docs/sdks/vue).

### Patch Changes

- [#3831](https://github.com/zitadel/nextgen/pull/3831) [`c54f478`](https://github.com/zitadel/nextgen/commit/c54f478d5461fc7788ad07acef745f64b7cbc8c8) - `POST /users?team_id=` now refuses a deactivated team with `400 user.invalid`. Adding a member at the same moment as the team or the user is deactivated, or the user is deleted, no longer leaves an active membership behind. The bootstrap user import now refuses a user file that names a deactivated team.

- [#4173](https://github.com/zitadel/nextgen/pull/4173) [`afca56a`](https://github.com/zitadel/nextgen/commit/afca56a49b3f7f30925bb518091bf1888d69e3c5) - The `zitadel-add-login` skill now detects Astro and Remix apps, and the help of `zitadel project create --public-prefix` names the prefixes they use.

- [#3952](https://github.com/zitadel/nextgen/pull/3952) [`2ce8a5a`](https://github.com/zitadel/nextgen/commit/2ce8a5a3e495b169c015b639a23a7fe6a68b2df6) - `POST /auth_attempts/{attempt_id}/challenges` and `POST /auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` now answer `404 att.not_found` when the attempt ID is the `registration_id` of a passkey enrollment. A `registration_id` is only for finishing the enrollment on `POST /users/{user_id}/passkeys/registrations/{registration_id}`.

- [#3816](https://github.com/zitadel/nextgen/pull/3816) [`d86fbd9`](https://github.com/zitadel/nextgen/commit/d86fbd9dc2f4a26638b646991b15fc7a4b7569d7) - Authenticated API requests make fewer database round trips: permission checks read the active catalog and platform-operator status in one query and share memoized decisions across gates within a request.

- [#4290](https://github.com/zitadel/nextgen/pull/4290) [`3c17915`](https://github.com/zitadel/nextgen/commit/3c17915fcb73845c589171f7ef87f9655256c56e) - The console's branding preview keeps a template inside the preview area, also what the template fixes to the window. A link in a `<zitadel-login>` with `preview-state` is no longer followed.

- [#4057](https://github.com/zitadel/nextgen/pull/4057) [`a1080ad`](https://github.com/zitadel/nextgen/commit/a1080adbcff7d612c8f370a7b474fdff7a942b91) - The cloud launcher also runs as a long-lived container off Vercel. `NEXTGEN_ENV` (`preview` or `production`; any other value gets production's rules) names the deployment instead of `VERCEL_ENV`. There the server serves the console it embeds at `/console`, keeps its own request IDs and idle timeout, and without `CRON_SECRET` purges audit events and drains background jobs itself. A Vercel deployment behaves as before.

- [#3947](https://github.com/zitadel/nextgen/pull/3947) [`f59d6ce`](https://github.com/zitadel/nextgen/commit/f59d6cece649cb174d57617929eba786642cb27f) - The hosted cloud no longer sends telemetry to Datadog. The cloud launcher exports traces, metrics and logs only to an OTLP endpoint the environment names (`OTEL_EXPORTER_OTLP_ENDPOINT` or a signal's own), with OpenTelemetry's default cumulative metrics unless `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` asks for another; a Datadog key on the environment no longer picks a backend. The cloud console no longer loads Datadog RUM.

- [#4273](https://github.com/zitadel/nextgen/pull/4273) [`6ae230f`](https://github.com/zitadel/nextgen/commit/6ae230fb694afe861067e12beb1e7612b414f279) - When a person unticks a permission on the consent screen that they had granted an app before, the app's earlier access ends and it continues with only what the person granted now. The same app on another device has to sign in again. `listMyConsents` and `auth.consent.granted` now name every scope the person granted, those that are asked about at every sign-in included. An app with a client metadata document that the project no longer admits loses its access at its next refresh and has to ask the person again. `auth.token.revoked` has two new reasons for this: `scopes_declined` and `client_not_admitted`.

- [#3830](https://github.com/zitadel/nextgen/pull/3830) [`0ada60c`](https://github.com/zitadel/nextgen/commit/0ada60c6e6bfcbd0a425a8678c47fececf802196) - The console's Branding screen holds the preview controls, the login preview and the values in one card. The flow selector is a filled button, and the values start at Appearance, without a second "Branding" heading.

- [#3829](https://github.com/zitadel/nextgen/pull/3829) [`8dafb90`](https://github.com/zitadel/nextgen/commit/8dafb9051a9ab688cd6c2f1cf5f2e2b4d9a28b98) - The console's CLI hints read the same on every panel: one sentence, with the command on its own line and a button that copies it. Applications, user schemas, login flows, release content and policies say `Edit locally and deploy via CLI.`, a project with no variables says `Set a variable via CLI.`, and the Branding panel gains the deploy hint. The hint no longer says that deploying creates a new revision, which a deploy without changes does not.

- [#3730](https://github.com/zitadel/nextgen/pull/3730) [`009240e`](https://github.com/zitadel/nextgen/commit/009240ed315009591668a64da16d32388fe915c4) - Console lists are consistent with each other: a row highlights only when clicking it opens something, names no longer underline on hover, IDs read in one monospace style, and the row menu stays pinned to the right edge. Login flows and Branding read every page of results, and search on the platform's Events covers every project.

- [#3278](https://github.com/zitadel/nextgen/pull/3278) [`3283cc8`](https://github.com/zitadel/nextgen/commit/3283cc840ddaa2f7061d12b49908632dbcaa3e5d) - The console's Login flows list uses the same table as the other directories and shows a getting-started card when a project has no login flows. A project with no invitations shows the same card, with Invite member left on the tabs' row, and so does the Invitations tab for someone who is not an admin. The document viewer's tabs now name the panel they control, and its source is a tab stop in every browser.

- [#4034](https://github.com/zitadel/nextgen/pull/4034) [`ee5de0f`](https://github.com/zitadel/nextgen/commit/ee5de0f27cba8b4d562351b3eb1293e8dcb74091) - The console's project sidebar follows the order of setting a project up: Overview, Users, Teams, Applications, User schemas, Authentication, Login flows, Branding, Deployments, Events, then Project settings, which is the row that was Settings and is found under that name in search too. Switching team from the top bar keeps the page you are on.

- [#4019](https://github.com/zitadel/nextgen/pull/4019) [`8ea8e6d`](https://github.com/zitadel/nextgen/commit/8ea8e6dadf54ee1e54018ab6fff8f0f31393abf2) - The console lays every screen out at one of three widths: most centre their content at up to 1120px, account settings at up to 704px, and Users and Events use the whole window. Titles line up with the table or card under them. Status, date and row-menu columns keep one width from table to table, and the column a row is known by (its name, user or release) takes the spare room and stays the widest.

- [#3931](https://github.com/zitadel/nextgen/pull/3931) [`1962534`](https://github.com/zitadel/nextgen/commit/19625346e3e40910ad40e558cf0e4a9b8501210e) - The console shows a project's origin as one link with its copy beside it, and shows the copy button of an ID or a value on hover or focus. The Add origin dialog says what a malformed URL should look like and which kind already holds a URL.

- [#3828](https://github.com/zitadel/nextgen/pull/3828) [`c31d5b0`](https://github.com/zitadel/nextgen/commit/c31d5b046c7535b012b4712d3aed1b0fab3493b4) - The console's user schema field table says `Yes` or `No` in its Required column, in place of a tick and a cross that made optional fields look like errors.

- [#4020](https://github.com/zitadel/nextgen/pull/4020) [`26cd7bd`](https://github.com/zitadel/nextgen/commit/26cd7bd23754e776fa52609a27960df5e317c571) - The console's sidebar collapses to a 48px icon rail, and its rows are 32px, muted until their screen is open. It starts collapsed on windows narrower than 1024px and keeps whichever state you choose with the toggle.

- [#3943](https://github.com/zitadel/nextgen/pull/3943) [`5b1c0f9`](https://github.com/zitadel/nextgen/commit/5b1c0f98282e06e0220d16db9108ecef6965c99b) - The console's sign-in and sign-up screens show the Zitadel logo over the card, in place of a page title and a paragraph. The card says "Sign in" or "Create account" with no line under it, and has no "Secured with Zitadel" mark.

- [#4035](https://github.com/zitadel/nextgen/pull/4035) [`e091496`](https://github.com/zitadel/nextgen/commit/e09149625134f0b4d3d88734cdb182fc9a0b3fd5) - The console's Teams screen, in a project with no team yet, shows the command that creates one and a link to the reference, beside the Add team button.

- [#4153](https://github.com/zitadel/nextgen/pull/4153) [`f535533`](https://github.com/zitadel/nextgen/commit/f53553382a3dc67b9184b1e1b1f95bebfe7d885a) - The console's Users page shows a project with no users how to create the first one, with a command that keeps each flag in one piece on a narrow screen, and a user's hover card no longer repeats what the user signs in with when that is already its title.

- [#4071](https://github.com/zitadel/nextgen/pull/4071) [`8257b08`](https://github.com/zitadel/nextgen/commit/8257b08633704c4c89182f2cc81bb8cba8860999) - Audit events are written in one database round trip, and requests that record several events, such as session creation, session exchange, token grants, and authorization code redemption, write them together in one statement.

- [#4094](https://github.com/zitadel/nextgen/pull/4094) [`0ce0f4e`](https://github.com/zitadel/nextgen/commit/0ce0f4e8d61eb036cd9d7732bfd0856253ad9cd4) - Listing events filtered by several values runs one query, the project-claim check reads the project and its owning team together, a platform operator's events read skips the second admin check, and `GET /users/me/projects` and `GET /sessions/me` reuse the session lookup's user and token status instead of querying again.

- [#4067](https://github.com/zitadel/nextgen/pull/4067) [`18d262d`](https://github.com/zitadel/nextgen/commit/18d262d381fddc86cb4e7622cc627c5a18fdaf32) - Background jobs take, complete, and fail leases in one database round trip each, deleting expired sessions removes their tokens and resource scopes in the same statement, and nested storage transactions no longer open a savepoint per call.

- [#4063](https://github.com/zitadel/nextgen/pull/4063) [`b588448`](https://github.com/zitadel/nextgen/commit/b5884489808fb24d647f01afcd4292b9f70510f6) - OAuth token, authorize, and discovery endpoints resolve the deployment and release in one query and reuse it across the request, assertion replay checks take one statement, and encryption keys are loaded together with their key-encryption keys and cached.

- [#4093](https://github.com/zitadel/nextgen/pull/4093) [`078a8a1`](https://github.com/zitadel/nextgen/commit/078a8a1079b5f464ce5b367180d51b5719c96729) - Exchanging a session reads the auth attempt's and the session's verified checks with the records themselves, promotes and prunes checks in one statement, and finalizes the session and its token in one round trip.

- [#4065](https://github.com/zitadel/nextgen/pull/4065) [`0ae86b2`](https://github.com/zitadel/nextgen/commit/0ae86b246b5a93bfa874ed9eabd997389ce9678d) - Starting and submitting a sign-in flow takes fewer database round trips: a new session is created in one statement, a flow submission reuses the auth attempt it already loaded, and user schema revisions are resolved in one query.

- [#4072](https://github.com/zitadel/nextgen/pull/4072) [`6f406d6`](https://github.com/zitadel/nextgen/commit/6f406d68f77ac7caf7f58cfaa48a2be62c2bcc60) - Listing and reading users returns attributes, team memberships, and the lifecycle owner team in one database query instead of one per hydrated part.

- [#3818](https://github.com/zitadel/nextgen/pull/3818) [`efd8faa`](https://github.com/zitadel/nextgen/commit/efd8faae14b805f8c41155ba3cde60b1a2acb72a) - On SQLite, a primary deploy that takes the project's current primary origins reads the project in one database round trip instead of two. Postgres still locks first and reads after the lock, so a deploy that waited for an origin change sees the origins that change committed.

- [#4334](https://github.com/zitadel/nextgen/pull/4334) [`2ac2d90`](https://github.com/zitadel/nextgen/commit/2ac2d900bf17017a25f6efdcc97031cfe0676d6a) - The location a logged error reports is now the function that raised it. It was that function's caller.

- [#4274](https://github.com/zitadel/nextgen/pull/4274) [`1068c47`](https://github.com/zitadel/nextgen/commit/1068c47a329d17426a1582cf59f3b46a910e0181) - The purge of events past their retention deletes in batches, so one that runs out of time keeps what it deleted and the next goes on from there.

- [#4321](https://github.com/zitadel/nextgen/pull/4321) [`4e5302f`](https://github.com/zitadel/nextgen/commit/4e5302ff5ffe57e9648e24213a41801ccdd4c35b) - The sign-in page of an expired preview now says that the preview expired and when, instead of showing the same message as a URL that never had a preview.

- [#4272](https://github.com/zitadel/nextgen/pull/4272) [`71ae919`](https://github.com/zitadel/nextgen/commit/71ae9191be9955dc02f50f00ef10ac0bd6c5f7d5) - The server now deletes the IP address and browser stored with a session when the session ends, and authorization requests and refresh grants a day after they expire. A background job that crashes or hangs no longer stops the other jobs or the server, and every failed job is logged as an error.

- [#3998](https://github.com/zitadel/nextgen/pull/3998) [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67) - A flow step submitted without an `Origin` header no longer takes its passkey origin from an `X-Forwarded-Host` the server cannot vouch for. A forwarded host is believed when it repeats `Host` or names the server's public base or a console origin; any other one must be one of the project's origins, as an `Origin` must, or the step is refused with `proj.origin_not_allowed`. An app whose proxy forwards its own host keeps working once that host is a project origin, as it already must be for its browsers.

- [#3827](https://github.com/zitadel/nextgen/pull/3827) [`01ddde7`](https://github.com/zitadel/nextgen/commit/01ddde7448154bbbb596dd01c9d8402d32f18d12) - The server refuses a login flow whose step offers `sso_providers` when the user schema it names does not enable `sso`, as `zitadel plan` already did.
  
  **Breaking:** In `@zitadel/config/validate`, `validateProject` no longer reports `sso/flow-enables-sso`; `validateFlowDefinition` does. Run `validateFlowDefinition` on each flow to keep the check. The id moves from `ProjectRuleId` to `FlowRuleId`.
  
  **Upgrading from an earlier version:** A flow saved that way before fails its next release build, until the schema enables `sso` or the step drops `sso_providers`.

- [`3cebb84`](https://github.com/zitadel/nextgen/commit/3cebb846dd25301f3c13bfa04e0fb797377a45ec) - Sign-in/sign-up steps and OAuth issuer requests now reuse the already-loaded project on the request context instead of reading the project from the database a second time.

- [#4065](https://github.com/zitadel/nextgen/pull/4065) [`0ae86b2`](https://github.com/zitadel/nextgen/commit/0ae86b246b5a93bfa874ed9eabd997389ce9678d) - Two requests on the same sign-in can no longer bind its credentials to different users: once a password, passkey or provider sign-in is verified on an auth attempt, the database refuses to change the attempt's user, and refuses a credential verified for any user but the attempt's. A request that loses this race gets `auth_attempt.invalid_request`, or restarts its flow.

- [#3969](https://github.com/zitadel/nextgen/pull/3969) [`8f4674f`](https://github.com/zitadel/nextgen/commit/8f4674f2e8771654f5492d048184f42dfe4077b6) - An identity assertion for nobody the platform can act for is refused with `access_denied` saying that its email is not at one of the connection's domains or that no active platform user has it, instead of naming a team.

- [#3767](https://github.com/zitadel/nextgen/pull/3767) [`486036e`](https://github.com/zitadel/nextgen/commit/486036e16ebfdd7d667d884a27c633221ac2a6cb) - Metrics no longer carry `service.version` or `vcs.ref.head.revision`. Spans and logs still do. A backend that turns resource attributes into tags puts both on every metric, so each deployment started new series of every instrument; with one version per commit that was most of the custom-metric volume.

- [#4217](https://github.com/zitadel/nextgen/pull/4217) [`96652fd`](https://github.com/zitadel/nextgen/commit/96652fd41f533eef3cf8129768acef6d284c3a53) - An API or MCP request with an OAuth access token is answered with `503 unavailable` instead of `500` when the database does not answer while the token's signing keys are read, so clients know to retry.

- [#3953](https://github.com/zitadel/nextgen/pull/3953) [`9659e82`](https://github.com/zitadel/nextgen/commit/9659e82ca627fad93fab0c549d62dd7f19d5ba33) - The OTLP HTTP exporters (traces, logs, metrics) send an export again, once, on a new connection when the connection they reused has died, instead of dropping the batch. On a host that pauses the server between requests, such as Vercel, the first export after a pause used to fail with a broken pipe. `OTEL_EXPORTER_OTLP_TIMEOUT` and its per-signal variants still bound each export.

- [#4288](https://github.com/zitadel/nextgen/pull/4288) [`6ffe720`](https://github.com/zitadel/nextgen/commit/6ffe7200038b06fe33382212006c06ad2ecee070) - The server's built-in list of addresses it fetches nothing from also has the documentation, multicast and reserved ranges, such as `240.0.0.0/4`. If you host something there, add its address or range to `httpclient.allow_list`; if you set `httpclient.deny_list` yourself, add the ranges you want denied to it.

- [#3729](https://github.com/zitadel/nextgen/pull/3729) [`cdc2e2f`](https://github.com/zitadel/nextgen/commit/cdc2e2f12d0edc8674b69794cce9af2560ef543a) - A passkey challenge no longer tells someone who knows only an account's login name whether that user has a passkey, how many, and their credential IDs: before a password, passkey or linked SSO sign-in in the same attempt, the challenge lists no credentials (`allowCredentials` is empty), in a flow and in the auth attempt API alike. The identified user still signs in with their own discoverable passkey, and a passkey of any other user fails like an invalid one. After a completed sign-in the challenge lists the user's passkeys as before, so a security key that is not discoverable still works as a second check; it no longer works right after the identifier step. A database failure while a passkey sign-in looks up the user's passkeys now answers with a server error, instead of rejecting the passkey and counting a failed check against the user.

- [#4225](https://github.com/zitadel/nextgen/pull/4225) [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62) - When the database fails while a password is checked, the person no longer reads that the password is wrong. The request gets a server error, and no failed check is recorded.

- [#3571](https://github.com/zitadel/nextgen/pull/3571) [`898f8f6`](https://github.com/zitadel/nextgen/commit/898f8f6f609562b9270bbc960e6e82f7d4e8aba9) - When the password policy refuses a password, the details of the error `user.password_policy_violation` now also name the policy and the operation that evaluated it: `"policy": "password"` and `"operation": "auth.factor.password.set"`, next to `violations`.

- [#3819](https://github.com/zitadel/nextgen/pull/3819) [`d40ba1f`](https://github.com/zitadel/nextgen/commit/d40ba1fd3b085addfd167e04687a41d7ccb59b56) - The server now caches pinned policy, branding, and OAuth settings revisions, active project encryption keys, user-schema designations, and resolved `/console/runtime.json` metadata in memory to reduce repeated database reads.

- [#4310](https://github.com/zitadel/nextgen/pull/4310) [`66b2f65`](https://github.com/zitadel/nextgen/commit/66b2f65cd44eda5a3e575ac1d01d2ef995bf2873) - On PostgreSQL, a crash while handling a request no longer leaves part of its changes in the database.

- [#3817](https://github.com/zitadel/nextgen/pull/3817) [`a0fb6f7`](https://github.com/zitadel/nextgen/commit/a0fb6f7f9eca2e701cf911894e8e9da2ef34d2d8) - Reading projects, deployments, and individual users now takes one database round trip instead of two by returning origins, deployment targets, and user attributes in the same query.

- [#4041](https://github.com/zitadel/nextgen/pull/4041) [`681f634`](https://github.com/zitadel/nextgen/commit/681f6348c40fb6a592da72aca4c7ee16232a0845) - Session CSRF and logout endpoints now validate session liveness in the same database query as token introspection, resource-scope lookups within a project run in one query instead of two, and empty user sub-resource pages skip redundant user-existence checks after authorization already confirmed the user.

- [#4323](https://github.com/zitadel/nextgen/pull/4323) [`8391006`](https://github.com/zitadel/nextgen/commit/839100616ae988b07f6f43839e6535157d3ad04e) - The `origins.shared_hosts` server setting is gone, and so is the `origin.unbounded` error code that nothing returned. The setting had no effect: the server already accepted every wildcard preview pattern as written. A configuration that still has it is ignored.

- [#4287](https://github.com/zitadel/nextgen/pull/4287) [`0b9ffc5`](https://github.com/zitadel/nextgen/commit/0b9ffc5afffb3673ea771a87fd7e662bcd1134b6) - The server reads at most 4 MiB of a request's body, and the API answers a longer one with `413 req.too_large`, which `@zitadel/api` throws as a `ReqTooLargeError`.

- [#4270](https://github.com/zitadel/nextgen/pull/4270) [`f361930`](https://github.com/zitadel/nextgen/commit/f361930cc6a1cfccc757df27cb8bc83b73adac2b) - Request events are written one at a time when writing them as a batch fails, and a request to start a login flow names its project on its event once the project serves the request. A request the project does not serve, because its origin is not allowed or nothing is deployed, leaves no request event.

- [#4277](https://github.com/zitadel/nextgen/pull/4277) [`d1c9f5c`](https://github.com/zitadel/nextgen/commit/d1c9f5c92d32c263834d8fe0ada03e16f5ef3f59) - A request that used a project secret on another project's path, which answers 403 `auth.project_mismatch`, is now recorded as a `request.api` event in the project the secret belongs to.

- [#4285](https://github.com/zitadel/nextgen/pull/4285) [`051be50`](https://github.com/zitadel/nextgen/commit/051be50a7f4ae93c4fdbcd0a123a1501335720b7) - The server looks only among users and teams for the user or team that you give a role, and only among users for the person who accepts an invitation.

- [#4089](https://github.com/zitadel/nextgen/pull/4089) [`6be5a60`](https://github.com/zitadel/nextgen/commit/6be5a60658125ef83effcef507b4ecbaf2c52592) - Every SDK has `signIn()` and `signOut()`. When `signOut()` ends a session, or finds that the session of the user the page shows has already ended, it fires `zitadel-signout` on `document`; the sign-out buttons fire it on their own element. The session hooks, `signOut()` and the widgets share one session per page, so a sign-out through any of them shows in all of them. A widget removed from the page before its sign-out answers does not navigate.
  
  **Breaking:** nothing waits for the listeners of `zitadel-signout` any more, and its detail no longer carries `waitUntil`. If something must finish before the user leaves, do it before you call `signOut()`. With `<zitadel-logout>` or `<zitadel-session>`, leave out `post-sign-out-url` and navigate yourself from the listener once your work is done.
  
  **Breaking:** `@zitadel/sdk-core/session` no longer exports `getSession` and `ZitadelGetSessionOptions`; read the session with `sessionStore()` or `useSession()`.

- [#3974](https://github.com/zitadel/nextgen/pull/3974) [`7ab6a51`](https://github.com/zitadel/nextgen/commit/7ab6a516e965a41b53e8c9bda45c82bc9330f3c9) - The Next.js, Nuxt and TanStack Start skills now cover what `setup` used to do. Next.js: `proxy.ts` (or `middleware.ts`) sits beside the `app` directory, and the root layout reads the session inside `<Suspense>` as the README does. Nuxt: `app.vue` renders `<NuxtPage />`, `vue.compilerOptions.isCustomElement` accepts the `zitadel-` tags, and a built server runs with `node --env-file=.env.local`. All three pin the dev port, and TanStack Start says how to merge into an existing `src/start.ts`.

- [#4057](https://github.com/zitadel/nextgen/pull/4057) [`a1080ad`](https://github.com/zitadel/nextgen/commit/a1080adbcff7d612c8f370a7b474fdff7a942b91) - `nextgen server --require-schema` refuses to start on a database that lacks a migration the build ships, instead of serving queries the schema cannot answer. It is goose's own pending check: it takes no migration lock, and on a database that was migrated before it only reads goose's version table, so it can run while a separate `nextgen migrate` runs and under a role that may not change the schema. A database a newer build migrated further passes; one that nothing migrated fails. The cloud launcher passes it in a container, where a release job migrates before the server rolls.

- [#4039](https://github.com/zitadel/nextgen/pull/4039) [`97d3ecd`](https://github.com/zitadel/nextgen/commit/97d3ecd095cefb5954d4b9a82b70206b04dc4d97) - Bearer credential verification (refresh-grant access tokens, ID-JAG delegations, and personal access tokens) now runs in a single database query without hydrating user attributes, and MCP tool calls reuse the verified bearer instead of authenticating twice.

- [#3824](https://github.com/zitadel/nextgen/pull/3824) [`ed1899d`](https://github.com/zitadel/nextgen/commit/ed1899d8b3682d145211a913af66f1b27ae26632) - `zitadel deploy` names the same schema on every run when two schemas the project already holds fail the release checks.

- [#4289](https://github.com/zitadel/nextgen/pull/4289) [`04be56b`](https://github.com/zitadel/nextgen/commit/04be56b0ad104e4a9aed83406cb0766fbab491b6) - A person who creates teams on the platform without a role there can now do so until they are the admin of 50 teams. Teams they are only a member of no longer count.

- [#3825](https://github.com/zitadel/nextgen/pull/3825) [`9536819`](https://github.com/zitadel/nextgen/commit/9536819fe45293200e45534ee492cc5b86677f30) - Two identical requests to add or remove a team member at the same instant no longer write `team.membership.updated` twice.

- [#4259](https://github.com/zitadel/nextgen/pull/4259) [`d66bcc8`](https://github.com/zitadel/nextgen/commit/d66bcc8493ad8e25175af9b0dae76eba9059299f) - The `http` trace exporter can send to a collector on a Unix socket: set `instrumentation.trace.exporter.endpoint` to `unix:///path/to/socket`. In the hosted cloud, the server and its jobs daemon send their spans to Vercel's own trace collector when the environment names no OTLP endpoint for them, so Vercel shows them in the trace of the request.

- [#3998](https://github.com/zitadel/nextgen/pull/3998) [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67) - Every `503` an API operation answers now carries `Retry-After: 1`, so a client knows it may send the request again after a second. The OAuth endpoints (`/oauth/v2/...`) answer `temporarily_unavailable` without it.

- [#4284](https://github.com/zitadel/nextgen/pull/4284) [`32974e1`](https://github.com/zitadel/nextgen/commit/32974e1d6fecd7be01f2074266796bbf76f44a2e) - A user's attributes are checked against their schema for at most one second: a create or update that needs longer answers `400 user.invalid` and says what to simplify, and a provider sign-in creates no user. A `pattern` with a large repetition such as `{0,1000}` counts as too long on a value of more than about 24,000 characters.

- [#3961](https://github.com/zitadel/nextgen/pull/3961) [`5d495eb`](https://github.com/zitadel/nextgen/commit/5d495eb78feb464cf8f88844bf40b64ac9d86cd7) - The skills' `vite.config` snippet no longer fails with `Invalid URL` when `ZITADEL_URL` is unset, as in CI, a fresh clone or a hosted build: the dev proxy falls back to the local server's address. The `zitadel-project` skill served on the MCP endpoint points at `zitadel-add-login` instead of `zitadel setup`.

## 0.11.0

### Minor Changes

- [#3494](https://github.com/zitadel/nextgen/pull/3494) [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802) - With `oauth.enabled`, the management API takes an access token the platform project's issuer signed for a person, as a bearer. The person acts with the grants their Console session has, on the operations a Console session may call, and the token's scopes are a ceiling on them: an operation that names a scope the token was not issued with answers `403` with the new error code `auth.scope_insufficient`, which those operations now list. The token ends when the person's session does. The platform project's issuer signs such a token for an authorization request that names the API with `resource` (RFC 8707), by the API's URL or the MCP endpoint's, with the scopes of the API it asks for: a resource the issuer has no API for answers `invalid_target`, and a scope the API does not define `invalid_scope`. `project.read` on such a token covers the reads of the project that name `project.write`. Through `search` it finds only the types whose read scope it also carries, such as `user.read` for users, and is refused with `auth.scope_insufficient` on any other. The invitation operations name the grant scopes in place of `project.write`, since an invitation ends in a grant: `grant.create` to create one, `grant.read` to read and `grant.delete` to cancel, with `user.read` for `expand=inviter`, and a replace with `replaces_invitation_id` needs `grant.delete` as well, plus `grant.read` when it sends no `metadata`; a project secret is unaffected, as its `project.write` covers every scope. An `expand` that reads another resource needs that resource's scope on such a token: `user.read` for a grant's `principal`, an invitation's `inviter` and a schema's `in_use`, `schema.read` for a flow definition's `user_schema`. A person's own reads take such a token too, each under the read scope of what it returns: `GET /users/me` and its `password`, `passkeys` and `identity_links` with `user.read`, `/users/me/projects` with `project.read`, `/users/me/teams` with `team.read` and `/users/me/schema` with `schema.read`; a project secret is answered on them as before. The new `GET /users/me/sessions` lists a person's own sessions, with the IP address and user agent each began with, to their session cookie or to such a token with `session.read`. The MCP endpoint shows such a token the tools its scopes cover, takes a token issued for the endpoint itself, which the API takes on the endpoint's calls only, and serves its protected-resource metadata (RFC 9728) at `/.well-known/oauth-protected-resource/api/v1/mcp`, named in the challenge of a `401`. Its instructions tell an agent signed in as a person to start with `getMyUser`, then `listMyProjects`.
  
  **Breaking:** in the Go client, the `403` of those seven `/users/me` reads is now an error with a `Code`, `sess.project_mismatch` or `auth.scope_insufficient` (`GetMyUserForbidden`, `ListMyProjectsForbidden` and so on, or `ErrorDetails`), in place of `SessProjectMismatch`. Switch on its `Code`.

- [#3425](https://github.com/zitadel/nextgen/pull/3425) [`9b03d39`](https://github.com/zitadel/nextgen/commit/9b03d391f890352856f212c58372a208a7348c83) - `POST /applications/query` lists a project's applications, with `slug` and `created_at` as filter and sort fields and cursor paging. The list holds the applications a release declares and the ones registered through `POST /applications`, each marked by `declared`, and never returns a client secret. `zitadel application list` and `zitadel application get <id>` read them from the CLI. See [`queryApplications`](https://preview.zitadel.com/docs/reference/api/applications/queryApplications).

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - A user already signed in on the issuer's origin is no longer asked to sign in again. `POST /flows` for an `auth_request_id` reads the browser's session cookie. An active session of the project answers a sign-in (`purpose: login`) at once when its client needs no consent or the user already gave it for every scope the request asks, when its user is active, of the flow definition's user schema, signed in within the request's `max_age`, for a client that holds a secret or is answered at an `https` address that is not a loopback one, and the one the request's `login_hint` names, if it names one. The response's step is terminal (`complete: redirect`) with the code in `redirect_uri`, no `handoff_token`, no flow cookie, and the live session's `session_id`. `prompt=login`, `prompt=select_account` and `prompt=create` still ask for a page, and so do a client that needs consent and any other `purpose`, such as `register` or `reauth`. The authorization endpoint now accepts `prompt=none` instead of refusing it with `interaction_required`. When no session can answer, the flow ends at once at the client's redirect URI with `error=login_required`, or `error=consent_required` when the client needs consent, and `session_id` is empty: a flow that ends as it starts creates no session. A refusal spends the request, so a later flow for it is refused with `flow.auth_request_invalid` rather than answered with a code. A `prompt=none` request that no flow definition resolves for gets `error=login_required` the same way, instead of an error response.

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - The authorization endpoint keeps what a request asks of the sign-in: its `prompt` values, its `max_age` (`prompt=login` is a `max_age` of 0) and its `login_hint`. It ignores a `prompt` value it does not know, and a `login_hint` longer than 254 bytes or with a NUL. `POST /flows` checks the `auth_request_id` before it picks a flow definition, so the request shapes the flow: `prompt=create` starts the project's registration in place of `purpose`, in the definition `flow_definition_name` names or else the one the audience picks, and signs the user in as `purpose` says when the project has no registration; `login_hint` pre-fills the identifier field. `hint.login_name` now pre-fills that field too, as it never did before, and a request's `login_hint` takes its place. `hint.login_name` is now at most 254 characters; a longer one is refused with `400`. Neither is submitted for the user. A first-party client's `prompt=consent` gets the consent step instead of `unauthorized_client`.

- [#3558](https://github.com/zitadel/nextgen/pull/3558) [`baea40c`](https://github.com/zitadel/nextgen/commit/baea40c0ff13161a2b1df7db9d2530f2a8786d78) - The platform project's issuer serves the `zitadel` CLI's client ID metadata document at `/oauth/cli-client.json` and accepts that URL as a client ID, so the CLI can sign a person in to any server, a local or self-hosted one included, without an outside host. The server answers that one URL from memory and never fetches it. The CLI is a public client with a loopback redirect and PKCE, never first-party, so the person always sees the consent step. It signs in where `oauth.client_documents` is on (the default), on the platform issuer only, and is not held to `oauth.client_document_hosts`, which names the outside hosts whose documents may be fetched. Every other URL on the server's own origin still names no client.

- [#3443](https://github.com/zitadel/nextgen/pull/3443) [`7279e1a`](https://github.com/zitadel/nextgen/commit/7279e1a7d70a35e968b1cfef35b3a58e3a24b5f7) - The console's sidebar has an Applications screen listing a project's applications, newest first: each with its clients, whether it comes from code or was registered through the API, and when it last changed. A project without one is told how to create it from the CLI.

- [#3623](https://github.com/zitadel/nextgen/pull/3623) [`c7c4229`](https://github.com/zitadel/nextgen/commit/c7c4229e4175236a4255e0f0bb964792f9119fc9) - The console's profile lists **Connected apps**: each app or agent you allowed to act for you, once however many APIs it asked for, with the scopes you granted, when, and the personal access tokens it created. **Revoke** asks first, then ends all of that app's access: its approval for each API, its refresh tokens and the personal access tokens it created. It has to ask you again the next time it signs in.

- [#3603](https://github.com/zitadel/nextgen/pull/3603) [`ecbd401`](https://github.com/zitadel/nextgen/commit/ecbd40151ea2622f640a0967db63931da1789441) - The console's login flow page opens with the flow's purposes and user schema, and draws the flow as a diagram with square connectors, a legend, a controls help and a full-screen view that works on a phone. Its header shows when the flow last changed, in place of when it was created.

- [#3463](https://github.com/zitadel/nextgen/pull/3463) [`c19c0e2`](https://github.com/zitadel/nextgen/commit/c19c0e252780d9a5f2902fbb34910d9a779c901b) - The console shows when the server runs without its OAuth authorization server (`oauth.enabled` off, the default). Project settings then show **Off on this server** over the origins, with no issuer URL or metadata link, the deploy and rollback drawers note that an enabled release takes effect once the server enables OAuth, and no change warns about issuers stopping, since none answers. `/console/runtime.json` carries the switch as `oauth_enabled`.

- [#3444](https://github.com/zitadel/nextgen/pull/3444) [`47dd7bb`](https://github.com/zitadel/nextgen/commit/47dd7bb608afbf015601ce638f68563c2941685c) - The console shows whether a release turns the OAuth authorization server on. The Deploy and Redeploy drawers say Enabled, Disabled or Unknown (its settings could not be read) for the chosen release, and the Roll back drawer for the release it restores; both hold the action until that is read, and name each origin whose issuer stops answering and why. A release's page shows **OAuth authorization server** with the same three states under Release content, below OAuth settings. In project Settings → General, each primary origin served with OAuth on shows its issuer URL for the SDK proxy, with a copy button and an **OAuth metadata** link, or No live deployment; one status over the origins says Enabled, Disabled, or Unknown when it could not be read. The platform project's origins show none, since its one issuer is the server's own. Editing or removing an origin that is an issuer names the issuer URL that stops working before you confirm. The setting stays read-only in the console. The rollback drawer is titled **Roll back deployment** and calls the deployments it offers Superseded, a release's page lists **Deployments of this release**, the revoke dialog is titled **Revoke release**, and a chosen radio button is filled, the member invitation's included.

- [#3569](https://github.com/zitadel/nextgen/pull/3569) [`c8c6ef6`](https://github.com/zitadel/nextgen/commit/c8c6ef62721c96e46795b44be0b85094d91ec687) - The console sends a `viewed_page` event to Zitadel's product analytics each time a page opens, from every server, self-hosted ones included. The event names the kind of page by its route's pattern (`/users/$userId`), never an address, an ID or a search term, and carries the server's kind, the screen size, a random ID kept in the browser and, while you are signed in, the SHA-256 of your user ID, never the ID itself; Mixpanel also records the browser's `User-Agent`. Turn it off with `console.analytics.enabled: false` or `NEXTGEN_CONSOLE_ANALYTICS_ENABLED=false`: the console then sends nothing and stores no ID. `/console/runtime.json` carries `analytics` while it is on.

- [#3687](https://github.com/zitadel/nextgen/pull/3687) [`e7d601e`](https://github.com/zitadel/nextgen/commit/e7d601ee60fb607c2b0cf18e44a14591e6b2e74e) - The console's user detail lists the user's passkeys, newest first, and shows whether a password is set.

- [#3562](https://github.com/zitadel/nextgen/pull/3562) [`0d2f2c6`](https://github.com/zitadel/nextgen/commit/0d2f2c6b21a768c2694f66ed27ec1658b864d737) - Writes that can take over or lock out a user of the platform project, and memberships in its teams, now need the caller to hold at least what the user holds or would gain, on every project; elsewhere they ask the user's project's `admin`; a refusal answers `permission_denied` with a `details.details.reason` ([ADR 094](https://github.com/zitadel/nextgen/blob/main/docs/adrs/094-project-permission-model.md) §4, §7).
  
  **Breaking:** `PUT /users/{user_id}/password`, the passkey registrations, `DELETE /users/{user_id}` and a `PATCH /users/{user_id}` that changes the schema's `x-identifier` attribute (such as `email`) ask `admin`, not `editor`, and, for a user of the deployment's platform project, refuse one who holds a role the caller lacks (`target_holds_more`); on the reserved platform project only an operator does them to another account (`operators_only`), or its admins where the deployment names no operator. Adding a member to a platform team that owns a project, through `POST /teams/{team_id}/memberships` or `POST /users` with `team_id`, or removing one with `DELETE /teams/{team_id}/memberships/{user_id}`, is for that team's active members and operators (`owning_team_members_only`); where the deployment names no operator, an admin of the platform project may add one to such a team that has no active member, and the events say so (`authorization.path` `owning_team_recovery`). A user of the platform project who holds roles on more than 200 projects is an operator's alone (`operators_only`). `DELETE /teams/{team_id}` is refused with `409 proj.last_owner` when it would deactivate the last active member of a team that owns a project, and on the platform project a team that owns an active account's lifecycle is an operator's to deactivate. Ask an admin of the project, or an operator, to make these changes.

- [#3645](https://github.com/zitadel/nextgen/pull/3645) [`c7a1464`](https://github.com/zitadel/nextgen/commit/c7a14645bda95407cde681a05495dd6f06b66c46) - `POST /projects` (`createProject`) takes a person's token, an access token issued for them or one of their personal access tokens, with the `project.write` scope. The project is then owned from the start by the person's personal team in the platform project, as a claim would attach it, and the answer names that team in the new optional `team_id`. A person without an active personal team is refused with `claim.no_personal_team` or `claim.personal_team_not_active`, and a token without `project.write` with `auth.scope_insufficient`. Without a credential the request is answered as before, with an unowned project to claim, and a project secret still counts as no credential. Through the MCP endpoint, `createProject` is now a tool for a person's token with `project.write`, its arguments read from the spec as every tool's are, and is not shown to a project secret.
  
  `updateMyUser` (`PATCH /users/me`) takes a person's token with `user.write`, and `lookupInvitation`, `acceptInvitation` and `rejectInvitation` take one with `grant.read`, `grant.create` and `grant.create`, as the person's session does. Each is now an MCP tool for a person's token with that scope. A project secret is still refused on all four.

- [#3480](https://github.com/zitadel/nextgen/pull/3480) [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab) - `createDeployment` (`POST /deployments`) is marked destructive in the OpenAPI document, as `rollbackDeployment` already was: both replace what a project serves. `@zitadel/api`'s `destructiveOperations` lists it, the server's MCP endpoint asks the person at the client before it sends one, and `zitadel api createDeployment` asks first too, so without a terminal it needs `--force`. `zitadel deploy`, `zitadel deployment create` and `zitadel preview` are unchanged: they already ask on their own terms.
  
  `setUserPassword` (`PUT /users/{user_id}/password`) is marked destructive as well: the password it replaces cannot be put back, and whoever sets one can sign in as that user. The MCP endpoint asks before it sends one, and so does `zitadel api setUserPassword`, which without a terminal now needs `--force`.

- [#3672](https://github.com/zitadel/nextgen/pull/3672) [`bcb459f`](https://github.com/zitadel/nextgen/commit/bcb459f29f9e41f04e254e136e5b866686266f26) - A request the server sends to another host, to read a client's metadata document, exchange a code with an identity provider or fetch a schema by URL, is traced as a client span under the span that sent it. The span names the method, host, port, scheme and status, and nothing of the URL's path or query. Before, that time showed only as unexplained time in the parent span: two thirds of a production token request.

- [#3541](https://github.com/zitadel/nextgen/pull/3541) [`0f61ea8`](https://github.com/zitadel/nextgen/commit/0f61ea85b0472e438dd62aa61656a6ccf2b5e26a) - A `request.api` event of a call an AI agent made through the MCP endpoint now carries `metadata.invoked_by: "mcp"`, so an agent's calls can be told from the same credential's direct calls to the API ([Investigate with events](https://preview.zitadel.com/docs/guides/investigate-with-events#list-the-requests-that-failed)).

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Each login flow keeps its state in a cookie of its own, `_zflow_{flow_id}`, in place of the one `_zflow` per host, so two sign-ins in one browser no longer end each other. A response whose flow `id` changed, after a pivot or a pop, moves the cookie to the new `id` and deletes the old one. A browser keeps the cookies of at most three flows: `POST /flows` deletes the oldest flow cookies the request carried beyond that, which ends those flows. `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit` no longer declare a `_zflow` cookie parameter, so the generated clients lose it: a client that is not a browser sends back the `_zflow_{flow_id}` cookie the last response set. Without it, `GET /flows/{flow_id}` answers `404` with `flow.not_found` and a submit answers `401` with `flow.cookie_invalid`. The operations name the cookie in a new spec extension, `x-zitadel-cookie`, which the `operations` export of `@zitadel/api` carries as `cookie`, and from which the CLI still refuses to call them. `<zitadel-login>` starts a new flow when the one in the URL answers `404` or `410`, and `@zitadel/testing`'s `seedSession` carries the per-flow cookie.

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Every response of a flow started with `auth_request_id` names the client that asks in a new `client` field: its `client_id`, its `application_id` when it belongs to an application, its name, the host of its redirect URI, the host of its metadata document for a client nobody registered, and `first_party`. A page can say what the user signs in to. The request's application now picks the flow definition by `audience.app_ids` in place of the page's `hint.app_id`, and a request whose client is gone is refused when the flow starts, with `flow.auth_request_invalid`.

- [#3343](https://github.com/zitadel/nextgen/pull/3343) [`1ddca80`](https://github.com/zitadel/nextgen/commit/1ddca8051e8e6bf0ed5f0001bdb8f07056a9743b) - Add hosted-cloud Cron drain for background jobs at `/cron/jobs` (`RunDueOnce` until empty or request budget) authenticated with `jobs.trigger_secret` / `CRON_SECRET`.

- [#3341](https://github.com/zitadel/nextgen/pull/3341) [`e0cc8a6`](https://github.com/zitadel/nextgen/commit/e0cc8a614769847ae52fc83363983d95e7eb46e9) - Add the shared `jobs.Engine` (RegisterWorker, Start/Close poll, RunDueOnce) above JobStatements, with zlog debug tracing of take/perform/heartbeat/complete/fail including the lease token.

- [#3340](https://github.com/zitadel/nextgen/pull/3340) [`7257436`](https://github.com/zitadel/nextgen/commit/7257436a7c60dbeb143fc404bbc8c4882008343d) - Add SQL-backed `jobs` and `job_schedules` storage (`JobStatements`) across PostgreSQL, Spanner, and SQLite as the foundation for background jobs.

- [#3642](https://github.com/zitadel/nextgen/pull/3642) [`0cba284`](https://github.com/zitadel/nextgen/commit/0cba284458864b73c8e9b783f38738941d474d50) - A tool call through the MCP endpoint now records its client: the call's `request.api` event carries `metadata.mcp` with the `clientInfo` name and version the client sent (answered to project admins only, as a user agent is), the MCP revision it speaks, and `confirmed: true` when the client sent the call again with a yes to the endpoint's question, which the client reports and the server cannot verify. Two new metrics, `zitadel.mcp.tool.calls` and `zitadel.mcp.confirmations`, count what became of each call and each question, by whether the client's revision can ask its user.

- [#3550](https://github.com/zitadel/nextgen/pull/3550) [`d171266`](https://github.com/zitadel/nextgen/commit/d1712662f61dcaa1c17f30af6f27682f2629eb0d) - The MCP endpoint (`/api/v1/mcp`) serves an Agent Skill through MCP's Skills extension (`io.modelcontextprotocol/skills`): `zitadel-project`, for an agent that holds only the endpoint's tools. It says how to find out which project and person a connection acts as, find out why a user could not sign in from the project's events, publish configuration as a release, invite a person and register an application. The skill ships in the server's binary, and no project can add one. Clients that read the extension, such as Claude Code and VS Code, list it with the server's tools.

- [#3480](https://github.com/zitadel/nextgen/pull/3480) [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab) - The server serves its API to an AI agent as Model Context Protocol tools at `/api/v1/mcp` (experimental). An MCP client sends a project secret as the bearer, and each tool is one operation of the API, called with that credential, so a call is authorized and recorded as the same request over HTTP is and the endpoint gives a caller nothing the API does not. A client is shown the tools its credential's scopes cover, by the scopes each operation names in the OpenAPI document, so a project secret is shown them all; a tool that deletes, revokes, rolls back, deploys or replaces a user's password asks the person at the client to confirm first, except `cancelInvitation`, which is sent as it is so that any client can end an invitation's link. A client on an MCP revision before `2026-07-28` cannot ask its user, so such a call from it is refused and not sent: the answer names the client's revision (`protocol_version`) and the one that can ask (`required_protocol_version`), and its hint tells the agent to have the person update the client or make the call in the Console or, unless it is one of the person's own, with `zitadel api`; the server's instructions say the same when such a client connects. A tool whose operation returns a credential, or a link that hands out a role or a project, says so in its description. A tool's description is the first sentence of its operation's, with a note added where that sentence alone would mislead an agent, as on `listEvents`, `search` and `listProjectMembers`. A tool whose operation requires a body lists `body` as required. An answer that is a JSON object comes back as the result's `structuredContent` as well as JSON text. A tool that returns a resource or a page of them takes `fields`, dot-paths such as `occurred_at` or `payload.operation_id` that cut each resource to what the agent needs, as the CLI's `--fields` does (on `search`, each of its `results`, with `searched_project_ids`, `more_projects` and `incomplete_types` kept); a path that matched nothing is named with the paths of the answer it likely meant, such as `schema.objectType` for `object_type`, in a note and as data in the result's `_meta` under `zitadel.com/fields`. A `project_id` a call leaves out is the credential's project, and a page or a call whose project the endpoint fills in names that project in its `_meta` under `zitadel.com/project_id`, with a note on an empty page. A note goes into an answer that is a JSON object, under `_notes`, so a client that shows its model only the `structuredContent` shows it too. A client can be connected to a narrower list: `/api/v1/mcp/x/users,teams` lists those tool sets (the API reference's sections, in snake_case), and `/readonly` after it, or alone, lists only the tools that read and refuses any write; `buildRelease` is listed where the URL names `build_release`. Set `mcp.enabled` (`NEXTGEN_MCP_ENABLED`) to `false` to turn the endpoint off.

- [#3638](https://github.com/zitadel/nextgen/pull/3638) [`8506e60`](https://github.com/zitadel/nextgen/commit/8506e60e0979ae9f71c82b0b163b262d5e2527a5) - `instrumentation.metric.drop` (`NEXTGEN_INSTRUMENTATION_METRIC_DROP`) names metric instruments the server records and exports nothing for, such as `db.client.operation.duration` and `ogen.server.duration` on a backend that bills per series and already times requests and statements from their spans. A name that is not one of the server's instruments stops the server from starting. See [Metrics](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#metrics).

- [#3499](https://github.com/zitadel/nextgen/pull/3499) [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77) - A server can name the hosts whose OAuth clients it admits without registration: set `oauth.client_document_hosts` (`NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`), for example to `claude.ai,chatgpt.com`. A client document on any other host is never fetched, and a client whose host leaves the list is refused its next refresh. The list is the new `auth.client.admit` [policy](https://preview.zitadel.com/docs/concepts/policies), which `zitadel policy test` evaluates too.

- [#3488](https://github.com/zitadel/nextgen/pull/3488) [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade) - The platform project's OAuth issuer serves a client that presents the URL of its client ID metadata document as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do: no registration and no secret. The [consent step](https://preview.zitadel.com/docs/reference/api/flows/createFlow) shows who publishes the client's name. Set `oauth.client_documents` (`NEXTGEN_OAUTH_CLIENT_DOCUMENTS`) to `false` to admit registered clients only.
  
  **Breaking:** the authorization endpoint's error redirects now carry `iss` (RFC 9207), and the metadata advertises it: a client that compares the whole redirect URL must accept the parameter.

- [#3629](https://github.com/zitadel/nextgen/pull/3629) [`8356ad9`](https://github.com/zitadel/nextgen/commit/8356ad94336fb516d8184b4f34664d914a2ec5cc) - A refresh grant, and so an agent or MCP client a person connected, no longer ends with the session the person consented in: signing out, revoking that session or the session expiring leave it working. A grant now lasts 30 days without a refresh and at most 90 days after it was given, and still ends when its user is deleted or no longer active, when the person revokes their consent to its client, when someone else sets the person's password, and when a refresh token it replaced is presented again. An access token issued from a grant carries the new `grant_id` claim beside `sid`, and the API checks that grant and its user on every call instead of the session, so a deactivated person's token is refused at once.

- [#3495](https://github.com/zitadel/nextgen/pull/3495) [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805) - The OAuth server issues refresh tokens: a client whose `grant_types` list `refresh_token` asks for `offline_access`, the consent screen shows it, and the token endpoint answers `grant_type=refresh_token` with a new access token and the refresh token that replaces the old one. The `auth.token.issued` and `auth.token.revoked` events of a refresh grant name its client in `client_id`. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth).
  
  **Breaking:** the token endpoint refuses a `resource` that is not the one the authorization request named, with `invalid_target`; it ignored the parameter before, so send the same value in both requests or leave it out of the token request. Its response now carries `scope` whenever the request was granted one. The `reason` of an `auth.request.exchange.failed` event has a new value, `resource_mismatch`.

- [#3574](https://github.com/zitadel/nextgen/pull/3574) [`b53ae42`](https://github.com/zitadel/nextgen/commit/b53ae42692160c55de0206b39dfe3f4dde4242de) - The OAuth server remembers a person's consent for 90 days: a client on the web is not asked again for scopes the person answered, unless it names one that returns a credential, a client on the person's device is asked each time with their last answer ticked, and `listMyConsents` and `revokeMyConsent` list and end a person's consents. `oauth.consent_skip` (`NEXTGEN_OAUTH_CONSENT_SKIP`, on by default) turns the skip off, so every client is asked with the person's last answer ticked; the hosted cloud runs with it off until people can revoke a consent from the Console. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth#what-your-users-are-asked).

- [#3629](https://github.com/zitadel/nextgen/pull/3629) [`8356ad9`](https://github.com/zitadel/nextgen/commit/8356ad94336fb516d8184b4f34664d914a2ec5cc) - A person can disconnect every app at once with `revokeMyConsents` (`DELETE /users/me/consents`), or **Disconnect all apps** on the console's account page: every consent ends, with every refresh token and unredeemed authorization code issued for them, including those of the project's own clients that never asked for consent. A password set for a user by someone else with `setUserPassword` now ends those first-party grants too, not only the consented ones. Each ending writes one `auth.token.revoked` event with the reason and the number of grants that ended.

- [#3640](https://github.com/zitadel/nextgen/pull/3640) [`8ab862d`](https://github.com/zitadel/nextgen/commit/8ab862df1cd7e47c12bcd9c36182b9208ec99034) - A client can end its own connection: every issuer now serves an RFC 7009 `revocation_endpoint`, named in its metadata, where a client revokes a refresh token, authenticated as at the token endpoint. Revoking any refresh token of a grant ends the whole grant, and every access token issued from it is refused from its next call; an access token alone answers `unsupported_token_type`. An administrator who may set a user's password can also disconnect every app of that user with `revokeUserConsents` (`DELETE /users/{user_id}/consents`), the counterpart of `revokeMyConsents`. Each writes `auth.token.revoked`, with `reason` `client_revoked` or `admin_revoked`.

- [#3494](https://github.com/zitadel/nextgen/pull/3494) [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802) - A sign-in now answers an OAuth authorization request: [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow) with `auth_request_id` ends in a redirect to the client with its code, and asks the person for consent first when the client is not the project's own. `<zitadel-login>` reads the request from the page's `auth_request` parameter and renders the consent step with the new `<zl-consent>` atom, which the built-in and the ejectable templates place; a template that leaves it out gets it back before its first button. The person chooses which scopes to grant: reading starts ticked, every change and delete takes a deliberate tick, and the client gets a token for the chosen scopes only. The scopes are in a section per access (view, create and change, delete), each closed to one line: a checkbox that grants all of it, how many of its scopes are granted, and a button that opens them. A login UI of your own names the grant in the `accept` submission's `fields.scopes`; when the request asks for an API's scopes, an accept that grants none of them, or leaves `fields.scopes` out, is refused with `400 flow.consent_scopes_invalid`. Word your API's scopes in your app's `locales` (`consent.scope.<scope>`).
  
  **Breaking:** a flow definition can no longer name a step `consent` or `account_choice`: the server inserts those steps itself, and the server, the meta-schema and the config validator refuse a definition that uses either name, so rename the step. `createFlow` now refuses an `auth_request_id` unless the browser holds the cookie the authorization endpoint set for that request and sends the request from the issuer's origin; it answers `400` with the new error code `flow.auth_request_invalid`.

- [#3480](https://github.com/zitadel/nextgen/pull/3480) [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab) - The OpenAPI document marks three facts on its operations, so a client can tell them without guessing from a method or a name: `x-zitadel-read-only` on a `POST` that changes nothing (a query, the search, a policy evaluation), `x-zitadel-plane: app` on an operation an application's backend calls while a user signs in, and `x-zitadel-returns-secret` on one whose response carries a credential. `@zitadel/api/generated/operations` carries them as `readOnly`, `plane` and `returnsSecret`.
  
  Eight operations whose summary still named an earlier operation name now open with the verb of their `operationId`: `deleteGrant` is "Delete a grant", `listVariables` and `listDeploymentVariables` are "List …", `setVariables` is "Set a project's variables", `createProjectClaim` is "Create a project claim", `publishIdp` and `publishApplication` are "Publish …", and `search` is "Search resources", since it searches the resources of projects and not the projects.

- [#3646](https://github.com/zitadel/nextgen/pull/3646) [`a969077`](https://github.com/zitadel/nextgen/commit/a969077fb9a5551c32f14e2fb028d422717604ec) - A person's token, an access token issued for them or one of their personal access tokens, now reaches the operations only a project secret could call, each at the role its handler asks: `querySessions`, `getSession`, `revokeSession`, `listProjectPreviews`, `removeProjectPreview`, `listDeploymentVariables`, `setVariables`, `deleteVariable`, `publishSchema`, `publishFlowDefinition`, `publishBranding`, `publishPolicy`, `publishIdp`, `listIdpRevisions`, `publishApplication`, `rotateApplicationClientSecret`, `createRelease`, `buildRelease`, `setUserPassword` and `deactivateTeam`. Each is an MCP tool for a person's token with its scope. `setUserPassword` now takes the new `user.set_password` scope instead of `user.write`. On the reserved platform project, a person writes its sign-in configuration (schemas, flows, branding, policies, variables, releases, identity providers, applications) only as a platform operator; where the configuration names no operator, no person writes it, and `revokeRelease` there, which a platform admin's session could call before, is refused too. A consent no longer remembers `user.set_password` or `variable.write`, the scopes of the operations that take a secret; their MCP tools say so, and the question an MCP client is asked before `setUserPassword` leaves the password out. `buildRelease` with a person's token now checks the kinds a bundle writes against the token's scopes, where it refused every non-empty bundle; a client asking for every scope the MCP endpoint lists now gets `oauth_settings.write` too, so it can build a release with OAuth settings. Every operation a person's token can call now lists `auth.scope_insufficient` among its errors. `createProjectClaim`, `getProjectClaimStatus` and `queryProjects` stay with the project secret.

- [#3563](https://github.com/zitadel/nextgen/pull/3563) [`348f144`](https://github.com/zitadel/nextgen/commit/348f1445634d18785ee025ee801fc326dcd8aece) - With `personal_access_tokens.enabled` (`NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED`, off by default; off, the operations answer `501` and no `zpat_` bearer is taken), a person who signs in to the Console can create personal access tokens for a CI job or an agent with no person at the keyboard: `createMyPersonalAccessToken` (`POST /users/me/personal_access_tokens`), `listMyPersonalAccessTokens` and `revokeMyPersonalAccessToken`. A token reads `zpat_…`; send it as `Authorization: Bearer <token>` to the management API or the MCP endpoint. It acts as the person who created it, on the operations an access token issued for them reaches, and its `scopes` cap what their grants allow on each call, so an operation that names a scope it lacks answers `403` `auth.scope_insufficient`. `expires_at` is required, at most 90 days away, and cannot be extended, and a person holds at most 50 that have not expired; the token also stops working when it is revoked, when its owner's password is set, while its owner is not active, and when its owner is deleted. Create one from a Console session that signed in within the last 15 minutes (later it answers `403` `tkn.pat_sign_in_required`), or with an access token that carries the new scope `personal_access_token.create`, which the consent step never ticks for you: the token then holds no scope that access token lacks, and its record names the client that created it. A personal access token never creates another. The server stores only the SHA-256 of the token's secret, and shows the token once. Its events name the person as actor (`human`), the token as `token_id` and `pat_shared` as `delegation_type`; `auth.token.issued` gains `type` and `expires_at` for it ([Give an agent a personal access token](https://preview.zitadel.com/docs/guides/personal-access-tokens)).
  
  **Setting a person's password ends their personal access tokens.** `setUserPassword` ends every token of that person that has not expired, so one created by someone who got into the account does not outlive the new password. A CI job or an agent that uses one answers `401` from its next call: create a new token for it after a password change. No session or access token from before the set creates one either, until the person signs in again. One `auth.token.revoked` event records it, with `reason` `password_set` and the `count` of tokens that ended.

- [#3553](https://github.com/zitadel/nextgen/pull/3553) [`3e7b828`](https://github.com/zitadel/nextgen/commit/3e7b828a81392add3477dc92706609e4aa72b54c) - The new `oauth.first_party_clients` setting names the clients the platform project's issuer signs people in to without asking for consent, such as the deployment's own Console and CLI ([Configuration](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md)). On that issuer an application's `first_party` flag no longer skips consent; every other project's issuer keeps it.
  
  **Breaking:** a client of the platform project's issuer whose application is marked `first_party` now asks the person for consent. List its client ID in `oauth.first_party_clients` to keep skipping it.

- [#3650](https://github.com/zitadel/nextgen/pull/3650) [`ca11c0b`](https://github.com/zitadel/nextgen/commit/ca11c0b729d8368f4211d1f5f3aeea9379578bca) - `platform.project_id` (`NEXTGEN_PLATFORM_PROJECT_ID`) no longer makes an ordinary project the platform project: an ordinary project as the platform project let its editors change the sign-in configuration of accounts that can be granted any project, including platform operators'. `proj_platform` without `bootstrap_project` keeps working for a platform project created before seeding.
  
  **Breaking:** the server refuses to start when `platform.project_id` is set to anything but `proj_platform`. Set `platform.bootstrap_project` instead, or remove `platform.project_id`, and the Console signs in to the first project created, as before.

- [#3508](https://github.com/zitadel/nextgen/pull/3508) [`ad22ce8`](https://github.com/zitadel/nextgen/commit/ad22ce83e0520361f2b5d019d5da396b2a10a747) - The API describes two events for a policy's decisions, `policy.evaluate.denied` and `policy.evaluate.allowed`, in a new event category, `policy`.

- [#3522](https://github.com/zitadel/nextgen/pull/3522) [`ef1f566`](https://github.com/zitadel/nextgen/commit/ef1f566e081e699e4b5d3318796c3d5cf0fa3394) - Record a `policy.evaluate.denied` event when a project's policy refuses an operation, such as a password that is too short. Set `events.policy.decisions` to `all` to also record the operations a policy admits, or to `none` to record neither. The events are written when the policy decides and can be missing when the database does not answer. The CLI's skill for AI agents says how to find what the password and sign-up policies refused with `event list --filter event_type=policy.evaluate.denied`.

- [#3634](https://github.com/zitadel/nextgen/pull/3634) [`fd26b4d`](https://github.com/zitadel/nextgen/commit/fd26b4d2e8d515b18bd12a91630ae41c823dd510) - **Breaking:** the server no longer runs on Google Cloud Spanner. `database.spanner` and `NEXTGEN_DATABASE_SPANNER` are gone, so configure `database.postgres` or `database.sqlite` instead; a configuration that still names Spanner fails to start. The `db.system.name` metric attribute no longer takes `gcp.spanner`.

- [#3644](https://github.com/zitadel/nextgen/pull/3644) [`427e289`](https://github.com/zitadel/nextgen/commit/427e289f98d0b5ac5008c851c56dfa76d3e2d6b6) - The server's line per request now reads like an access log line, its method, path, status and duration (`POST /api/v1/projects 201 12ms`), instead of `request served`. Every log line carries `instrumentation.service_name` as `service` and `instrumentation.service_version` as `version`, telemetry export failures log at `WARN`, and per-read `getting project` lines moved to `DEBUG`.
  
  **Breaking:** log queries on the request line's fields change. They are no longer grouped under `request` and take OpenTelemetry's HTTP names: `http.request.method`, `url.path`, `http.route`, `http.response.status_code` and `http.response.body.size`; `operation_id` and `duration` keep theirs.

- [#3561](https://github.com/zitadel/nextgen/pull/3561) [`9693d9c`](https://github.com/zitadel/nextgen/commit/9693d9c7df7f3d6eaa57ff6e65e40698c30b3b36) - `rotateApplicationClientSecret` (`POST /applications/{application_id}/client_secret/rotate`) replaces a confidential client's secret and returns the new one once. `previous_secrets: revoke` ends the secrets the client held at once, for a secret that leaked; `keep_one_day` keeps them working for 24 hours, so a planned change signs nobody out. The call records `application.client_secret.rotated`, whose payload now says when the previous secrets end. On the MCP endpoint it is a tool that asks the person before it runs and says that its answer holds a credential.

- [#3592](https://github.com/zitadel/nextgen/pull/3592) [`be3f431`](https://github.com/zitadel/nextgen/commit/be3f431f5bde8aad42aecfdb8d702ec3bbed99ca) - `POST /search` ([Search](https://preview.zitadel.com/docs/reference/api/search)) finds applications: `types: ["application"]` matches an application's `slug` and the `name` of its newest revision, or its id, and a result is titled by the name with the slug beneath. An access token issued for a person needs `application.read` to search them. The applications that exist are indexed when the server upgrades. The console's search lists applications too, and opens one on its page.

- [#3586](https://github.com/zitadel/nextgen/pull/3586) [`432e1b7`](https://github.com/zitadel/nextgen/commit/432e1b7701ecbd144b11cfb99ba2469db6275c17) - `POST /search` ([Search](https://preview.zitadel.com/docs/reference/api/search)) now answers `searched_project_ids`, the projects it read, newest first, beside `more_projects`. An empty result now says where nothing was found, which matters most when a console session or a person's token searches without `project_id`.

- [#3680](https://github.com/zitadel/nextgen/pull/3680) [`fccdfc3`](https://github.com/zitadel/nextgen/commit/fccdfc36e245371c7ee6792a5911438bed610c21) - Log lines of the server's internal services nest their fields under `svc` instead of `service`, so they keep the top-level `service` every line carries. Before, the `service` group overrode it in JSON output, and a backend that reads `service` as the line's service, such as Datadog, filed those lines under an object.
  
  **Breaking:** log queries on these fields change from `service.*` to `svc.*`, for example `svc.service_name`.

- [#3552](https://github.com/zitadel/nextgen/pull/3552) [`eeda0ea`](https://github.com/zitadel/nextgen/commit/eeda0eacb8e74519e8bbeed77cc1a0dc32f93225) - A session is now read and revoked by its own user, an admin of its project and the deployment's operators; `POST /sessions/query` lists a project's sessions to its admins only. `GET /events` and `GET /events/{event_id}` answer the IP and user agent a request came from (`metadata.client.ip`, `metadata.client.user_agent`) only to an admin of the project.
  
  **Breaking:** a viewer or an editor of a project no longer reads where a request came from in its events: both fields are absent from what they read. A project secret is unaffected, as it administers its own project. Give someone who needs these fields the admin role on the project.

- [#3342](https://github.com/zitadel/nextgen/pull/3342) [`8fb3a83`](https://github.com/zitadel/nextgen/commit/8fb3a83cce85b94829b85da85888a79c2a0dec42) - Add the `sessions.gc` background reaper: delete expired sessions with a filter (`DeleteSessions`), emit Path B `session.expired` with a system actor for each deleted row, and log the deleted count per run on the self-hosted jobs Engine poll.

- [#3471](https://github.com/zitadel/nextgen/pull/3471) [`51f6f2d`](https://github.com/zitadel/nextgen/commit/51f6f2dce9ec256b8cc37bfab8c75dcbf33f453f) - Add an existing user to a team with [`createTeamMembership`](https://preview.zitadel.com/docs/reference/api/teams/createTeamMembership), and remove a member with [`deleteTeamMembership`](https://preview.zitadel.com/docs/reference/api/teams/deleteTeamMembership). Both need the `admin` role on the team's project and send a `team.membership.updated` event. The last active member of a team that owns a project cannot be removed.

- [#3639](https://github.com/zitadel/nextgen/pull/3639) [`18a313e`](https://github.com/zitadel/nextgen/commit/18a313e1360cfb298b5c04a06696b17b3492d251) - Telemetry names more of what a request reached and which build served it. The server span of a request outside the API, such as the MCP endpoint, the OAuth endpoints, the IdP callback or the CSP report, is named after the path pattern that took it and carries it as `http.route`, where it carried only the method. `instrumentation.service_version` (`NEXTGEN_INSTRUMENTATION_SERVICE_VERSION`) sets the `service.version` of every signal in place of the release version, so a backend can tell deployments of one release apart; and a binary built with a commit stamped in names it and the repository as resource attributes (`vcs.ref.head.revision`, `vcs.repository.url.full`), which Datadog links errors and spans to the source by. See [Telemetry identity](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#telemetry-identity).

### Patch Changes

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - The authorization endpoint answers a `POST` from another site, or from a browser that does not say where it came from, with a `303` to the same request as a `GET`. A browser sends no `SameSite=Lax` cookie with another site's `POST`, so the endpoint could not see the binding cookies it held and expired none of them; the `GET` sends them, and a browser keeps at most 10. A `POST` from the issuer's own site is answered as before. `auth_request_id` on `POST /flows` now says that a request stays open 15 minutes from the authorization endpoint's redirect, however long its flow takes.

- [#3562](https://github.com/zitadel/nextgen/pull/3562) [`0d2f2c6`](https://github.com/zitadel/nextgen/commit/0d2f2c6b21a768c2694f66ed27ec1658b864d737) - `POST /users` with a `team_id` that names no team of the user's project answers `400 user.invalid`, not `500 internal`.

- [#3683](https://github.com/zitadel/nextgen/pull/3683) [`f427938`](https://github.com/zitadel/nextgen/commit/f42793820739e79a47dfcf70a2b8019e0ae85641) - Database query spans carry `db.namespace`, the database the server connects to, so tracing backends such as Datadog infer the database as a datastore and a catalog entry for it receives the server's queries.

- [#2218](https://github.com/zitadel/nextgen/pull/2218) [`fdec3eb`](https://github.com/zitadel/nextgen/commit/fdec3eb4c997d4412d5954bc5f47572991629832) - `POST /flows` now checks the `redirect_uri` a caller sends: it must be a page on the origin that sent the request, as an absolute URL or a path such as `/dashboard`. A target on another site, one a browser could read as another host, a request without an `Origin` header, or a `redirect_uri` sent together with `auth_request_id` is refused with `400 req.invalid`. Before, any address was stored and the sign-in ended by sending the browser there.

- [#3486](https://github.com/zitadel/nextgen/pull/3486) [`019709f`](https://github.com/zitadel/nextgen/commit/019709fd90e1cfe8d51ebde3573985c8c57afa27) - The grant operations name the scopes the permission catalog gives them in the OpenAPI document, `grant.create` on `createGrant`, `grant.read` on `getGrant` and `queryGrants`, and `grant.delete` on `deleteGrant`, where they named the project's scopes; a full project secret still covers every operation.

- [#3644](https://github.com/zitadel/nextgen/pull/3644) [`427e289`](https://github.com/zitadel/nextgen/commit/427e289f98d0b5ac5008c851c56dfa76d3e2d6b6) - The MCP endpoint no longer offers list-changed notifications for its tools and resources, which it never sent: a client that followed the offer held a `subscriptions/listen` stream open until the server's 30-second write timeout cut it, and opened the next one a second later. A request to the endpoint also carries its JSON-RPC method on its server span as `mcp.method.name` (`_OTHER` for a method the specification does not name), so a tool call can be measured apart from the lists on the same route.

- [#3469](https://github.com/zitadel/nextgen/pull/3469) [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49) - `<zitadel-login>` marks a checkbox the user schema pins to `const: true`, such as accepting terms, with the required asterisk and blocks the step until it is ticked. The flow API now returns that rule as `validation.const` on the field.

- [#3658](https://github.com/zitadel/nextgen/pull/3658) [`5dcbb00`](https://github.com/zitadel/nextgen/commit/5dcbb001a69e71d0b8d094ce5e8cde1659c0a96a) - A request to an OAuth endpoint is traced under that endpoint's route, such as `/oauth/{tenant}/token` or `/oauth/authorize`, and its request log line carries that route as `http.route`. Before, every authorize, token, revoke, JWKS, userinfo and end-session request had the server span route `/oauth/` and no route on its log line, so their latency and errors could not be told apart.

- [#3537](https://github.com/zitadel/nextgen/pull/3537) [`37af320`](https://github.com/zitadel/nextgen/commit/37af320865fcd7cc1eb2f4e2e999d72a003e1965) - The events the OAuth authorization and token endpoints write name their client in `client_id`, as every other event does, so `GET /events?client_id=…` finds the tokens a client was issued beside the requests it made with them: `auth.request.created` names the client the authorization request names, `auth.request.exchange.failed` the client that presented the code, and the `auth.token.issued` of a redeemed code the client it was issued to. They left `client_id` empty before and named the client only in the payload, which they still do.

- [#3627](https://github.com/zitadel/nextgen/pull/3627) [`296185c`](https://github.com/zitadel/nextgen/commit/296185c2d8d8c34bfcc71078d73ecb9a5ec39aaa) - A login flow that offers passkey registration right after the identifier step no longer lets someone who knows an account's login name add their own passkey to it and sign in: adding a passkey to an existing user now takes a password, passkey or SSO sign-in first and is otherwise refused with `400 att.invalid_request`.

- [#3585](https://github.com/zitadel/nextgen/pull/3585) [`75ac18f`](https://github.com/zitadel/nextgen/commit/75ac18fcdeae92a9d5ba361ac6d6d64968f1a5aa) - A request body that names no variant, such as `evaluatePolicy` sent `{}` or an unknown `operation`, is now refused with `req.invalid` naming the property it lacks in `details.fields` (`operation`, `kind` or `type`), where the answer named no field before.

- [#3554](https://github.com/zitadel/nextgen/pull/3554) [`2398684`](https://github.com/zitadel/nextgen/commit/2398684a3addfab10fcd08980af2cf12c194773e) - A request body the API cannot read is refused as `req.invalid` naming the field it got wrong for a value of the wrong type and for a field the body has no property for too, and a field below the top is named by its whole path, such as `application.name` rather than `name`.

- [#3671](https://github.com/zitadel/nextgen/pull/3671) [`328d7a3`](https://github.com/zitadel/nextgen/commit/328d7a3aa2e4192170cc4bf5af4edddb19db5c0b) - The server exports its telemetry without holding a response: with `instrumentation.idle_flush` set, the first request after one that left the server idle starts an export of the spans and metric points the server holds in the background, bounded by that duration, while it keeps the instance running. On a host that pauses an idle instance, such as Vercel, an export the pause cut off was lost, about 4% of the server spans in production; waiting for the export before the response instead cost requests far from the telemetry intake 200 to 500 ms. The cloud launcher sets it to one minute on Vercel.

- [#2976](https://github.com/zitadel/nextgen/pull/2976) [`a625978`](https://github.com/zitadel/nextgen/commit/a625978b24fb01f9e1932096f24f28ee5d780870) - A trace exporter without `batch_duration` now sends its spans every 5 seconds, or as `OTEL_BSP_SCHEDULE_DELAY` says, instead of keeping a CPU core busy while the server is idle.

## 0.10.0

### Minor Changes

- [#3365](https://github.com/zitadel/nextgen/pull/3365) [`054624f`](https://github.com/zitadel/nextgen/commit/054624f867bccdabe5a284fb9fe95934e3ddac2f) - `POST /applications` now honors the `Idempotency-Key` header for 24 hours. A retry with the same key and body writes no revision. It replaces the secrets of the clients the first request created and returns the new ones, so a lost response no longer loses the secrets. The same key with another body is refused with `422 app.idempotency_key_reused`. See [`publishApplication`](https://preview.zitadel.com/docs/reference/api/applications/publishApplication).

- [#3378](https://github.com/zitadel/nextgen/pull/3378) [`074a400`](https://github.com/zitadel/nextgen/commit/074a400c74c8929a5b3359fab0fb827c7ed2a8b6) - `zitadel settings oauth enable` turns the project's OAuth authorization server on: it writes `.zitadel/oauth/oauth.json`, the one settings file beside the branding descriptor, and `zitadel deploy` ships it as the release's `oauth` resource. A release without the file leaves the authorization server off. `@zitadel/config` exports the file's `oauthConfigSchema`, its `oauth-settings.json` meta-schema and `OAUTH_FILE_SCHEMA_REF`, and the OpenAPI description of the OAuth settings names the file.

- [#3387](https://github.com/zitadel/nextgen/pull/3387) [`f97f7e6`](https://github.com/zitadel/nextgen/commit/f97f7e61e69855e5a1d1ea97db8ab96dfb680f06) - The console's application page says whether a release declares the application (Code) or the API registered it (Registered). Each client shows its secret: configured for a registered client, the variable holding it for a declared one. For a declared application, the page says to edit a client locally and deploy.

- [#3257](https://github.com/zitadel/nextgen/pull/3257) [`44f8d9b`](https://github.com/zitadel/nextgen/commit/44f8d9b3a0583517eab198ddd8075e7f9ad12c61) - The console's login flow screen draws the flow as a canvas: a card per step sketching its fields and actions in the project's branding, and a named arrow per transition. It zooms by Ctrl or ⌘ and the wheel, a pinch or the keyboard, pans by drag, opens full screen, and isolates a step's transitions in and out on hover or focus.
  
  `@zitadel/components` exports `brandingDeclarations(branding, side)`, the `--zl-*` values a branding revision paints for one side, for hosts that set them on an element rather than adopting the stylesheet.

- [#3223](https://github.com/zitadel/nextgen/pull/3223) [`1eb99e9`](https://github.com/zitadel/nextgen/commit/1eb99e90464e7a2a6691b804ce36588ad5a49af1) - In the console, the Members tab of a project's Settings lists one row per person and per team with a role on the project, with the role and when it ends. The team that owns the project is badged Owner. A team opens to the people who hold the project through it. A row's menu removes its access, or, where it holds more than one role, the weakest.

- [#3201](https://github.com/zitadel/nextgen/pull/3201) [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8) - A release can declare applications: `POST /releases/build` takes `applications`, served by the deployments of that release ([docs](https://preview.zitadel.com/docs/reference/api/releases/buildRelease)), and a deploy is refused while a declared client's `${{ NAME }}` secret variable has no value, holds a plain value, or holds a secret that is empty or not a string. `GET /applications/revisions/{revision_id}` reads what a release pins, and the console's release detail lists the applications and OAuth settings it pins.
  
  `zitadel deploy` sends the applications under `.zitadel/applications/<slug>.json` with the release, and `deploy --dry-run` shows an added, changed or removed application in its diff. Before anything is uploaded, a deploy refuses a file that breaks the application schema, a client without a `client_id`, a confidential client that does not name its secret as a `${{ NAME }}` variable, two files with one slug, two clients with one `client_id`, and a secret variable another client or a connection names, and it refuses a secret variable the project lacks or holds as a plain value. `setup` copies the schema to `.zitadel/meta/application.json`, so editors check the file's shape. `@zitadel/config` exports `applicationConfigSchema` and `declaredApplicationIssues`.

- [#3371](https://github.com/zitadel/nextgen/pull/3371) [`9765b76`](https://github.com/zitadel/nextgen/commit/9765b76066bc46b9100bf87671d7e427a47f4d50) - Events carry a `correlation_id` that joins the requests of one sign-in, invitation or project claim. `GET /events` ([docs](https://preview.zitadel.com/docs/reference/api/events/listEvents)), `zitadel event list --filter correlation_id=…` and the console's Events search filter by it. A sign-in keeps one ID from its authorization request to its token. An invitation's `journey_id` is that ID. A traced request's event names its trace in `metadata.trace_id`.

- [#3260](https://github.com/zitadel/nextgen/pull/3260) [`478000d`](https://github.com/zitadel/nextgen/commit/478000d0d112b17a98a3f97dec3b0f61a04b97ee) - The [events API](https://preview.zitadel.com/docs/reference/api/events) and its [webhooks](https://preview.zitadel.com/docs/reference/api/event-webhooks) have a new type, `auth.request.exchange.failed`: an app presented an authorization code and a check refused it. It carries the app's `client_id` and a `reason`, and the console's "Only failures" filter includes it. The login does not issue codes yet, so nothing writes it for now.

- [#3261](https://github.com/zitadel/nextgen/pull/3261) [`59e66d2`](https://github.com/zitadel/nextgen/commit/59e66d27885df30d8f19cb29b275c799ae0dd43b) - With `oauth.enabled`, `/oauth/<project_id>/jwks`, the `jwks_uri` of a project's issuer, serves the public keys of the project's token signing keys as a JWK set, so a backend can verify the project's access tokens. The set does not depend on the project's release: a release that turns OAuth off leaves it up, so tokens issued before stay verifiable until they expire. A project that does not exist answers 404. A verifier may cache the set for `oauth.jwks_max_age`, 5 minutes by default.

- [#3262](https://github.com/zitadel/nextgen/pull/3262) [`1d947b8`](https://github.com/zitadel/nextgen/commit/1d947b853aaf7ef8c227dff50f6e0a7bfa0b07b1) - The token endpoint `/oauth/<project_id>/token` exchanges an authorization code for an access token: a JWT signed with the project's key, valid for five minutes, or until the session ends if that is earlier. The application authenticates with its client secret, in the `Authorization` header or in the form. No refresh token or ID token is issued yet, and the login does not issue codes yet.

- [#3300](https://github.com/zitadel/nextgen/pull/3300) [`938e678`](https://github.com/zitadel/nextgen/commit/938e6787b788e8a61dae7b88ffde01f6e7a57cc1) - `GET /projects/{project_id}/admins` is removed; list a project's admins with [`GET /projects/{project_id}/members?relation=admin`](https://preview.zitadel.com/docs/reference/api/projects/listProjectMembers).
  
  **Breaking:** calls to `/projects/{project_id}/admins` and the `listProjectAdmins` client method no longer exist. Call `listProjectMembers` with `relation=admin`: it returns the same people, under `members`, each with `relation` and `sources`.

### Patch Changes

- [#3292](https://github.com/zitadel/nextgen/pull/3292) [`d0ecae9`](https://github.com/zitadel/nextgen/commit/d0ecae9c6ac6b46f92ccf73f8009fb3190a6f871) - The console's flow canvas opens already fitted to its card, and Ctrl with a mouse wheel zooms at the wheel's pace in every browser. A step that has keyboard focus keeps its transitions isolated while the pointer moves over other steps.

- [#3298](https://github.com/zitadel/nextgen/pull/3298) [`9a4c6f2`](https://github.com/zitadel/nextgen/commit/9a4c6f25ef523526661b5da02152a0c49e7e32c8) - The console's invitation page now shows which account is signed in and offers **Use another account**, so an invitation is not accepted with the wrong one. A link left open in a tab is no longer shown to a different account that signs in there later.

- [#3403](https://github.com/zitadel/nextgen/pull/3403) [`2bb8ff3`](https://github.com/zitadel/nextgen/commit/2bb8ff38016ce390e2de7f11e5af1edeedc18a68) - The console's invitation page now tells someone who already has access to the project which role they have, and no longer offers **Join project** or **Decline invitation** to them. The invitation stays pending for the person it was meant for.

- [#3339](https://github.com/zitadel/nextgen/pull/3339) [`b869030`](https://github.com/zitadel/nextgen/commit/b869030d12f39846ba1717ccbc0d985acadfdf20) - In the console's **Invite member** dialog no role is preselected any more, and **Create invitation** stays disabled until you pick one, so a link no longer grants Admin by default. People who are not admins of a project no longer see **Invite member**, and the Invitations tab tells them only admins can see invitations instead of showing an error.

- [#3277](https://github.com/zitadel/nextgen/pull/3277) [`a944d25`](https://github.com/zitadel/nextgen/commit/a944d252289dd3ade13476187c4d48cef1f696be) - The console's project Settings → General page titles its first card "Project details", draws Add origin as an outlined button and each origin's menu with a vertical three-dot icon, and shows variable values in a monospace face. On a narrow screen, the Variables and Secrets table scrolls inside its card.

- [#3358](https://github.com/zitadel/nextgen/pull/3358) [`d0b5f3f`](https://github.com/zitadel/nextgen/commit/d0b5f3ff053f2faa2f9799c63bd19d777050b1e8) - Building a release again with unchanged flow definitions reuses the stored flow revision when a step declares a gate without `config`. Before, every build stored a new revision of that flow and a new release.

- [#3201](https://github.com/zitadel/nextgen/pull/3201) [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8) - A deploy is refused with `dep.variables_not_secret` when an identity provider's `client_secret` names a variable stored as a plain value, or as a secret that is empty or not a string, instead of every sign-in through that provider failing.

- [#3360](https://github.com/zitadel/nextgen/pull/3360) [`1b95cfd`](https://github.com/zitadel/nextgen/commit/1b95cfdfd270d3251ce6df8ed697947758ddea6d) - Accepting or declining a project invitation as someone who already has access to the project, through a grant, a team, the owning team or operating the deployment, now answers `409 inv.already_member` with their role and leaves the invitation pending for the person it was meant for, and `lookupInvitation` returns that role as `membership` before either is called.

- [#3026](https://github.com/zitadel/nextgen/pull/3026) [`20d1a9f`](https://github.com/zitadel/nextgen/commit/20d1a9f8ffa09eaf630bbb8fcbeb75cff4ae57fb) - A passkey sign-up with an email that already has an account now shows that the account exists before the browser asks to save a passkey. Before, the browser saved the passkey first and the server refused it, which left an unusable entry in the password manager.

- [#3435](https://github.com/zitadel/nextgen/pull/3435) [`0e71400`](https://github.com/zitadel/nextgen/commit/0e71400dc331fe759fec81bbcad35f96f5d9900a) - Request and correlation IDs now say what they are. A new correlation ID is `corr_` and 32 hex digits, and the console's Events search takes `corr_…` straight to its chain. A request ID taken from a proxy (`server.request_id_header`) is now `req_` and the proxy's ID, as a minted one is: on the hosted cloud, search Vercel's logs for the part after `req_`.

## 0.9.0

### Minor Changes

- [#2978](https://github.com/zitadel/nextgen/pull/2978) [`a106883`](https://github.com/zitadel/nextgen/commit/a106883f23592c2715d74477bcfa0d9b0d5067db) - Add project invitations to the console: the project's Settings now has a Members page, where an Invitations tab creates, replaces and cancels invitation links beside the people who have access, and the page a link opens to accept or decline.

- [#3066](https://github.com/zitadel/nextgen/pull/3066) [`15cfcc3`](https://github.com/zitadel/nextgen/commit/15cfcc3e861a584936aac54dd4735b856bf73027) - Remove Add admin from the console's Members page: a colleague is given access to a project with an invitation link, and the Members tab lists and revokes access.

## 0.8.0

### Minor Changes

- [#3214](https://github.com/zitadel/nextgen/pull/3214) [`7642a50`](https://github.com/zitadel/nextgen/commit/7642a50a60e397af8a3782366b93eb36a2004b4b) - The console shows an application at `/applications/{application_id}`: each OAuth client with its client ID, type, grant types, redirect URIs and document as JSON or YAML. The page is read-only and opened by its URL; the console does not list applications yet. `GET /applications/{application_id}` now also accepts a console session with access to the project.

- [#3073](https://github.com/zitadel/nextgen/pull/3073) [`f764fd6`](https://github.com/zitadel/nextgen/commit/f764fd69f3fff15a23d46746fc03c99730207f28) - Invitations record who accepted or declined them and when as `responded_by` and `responded_at`, replacing `accepted_by` and `accepted_at`; `status` says which. Declining keeps the invitation's `metadata`, so administrators still see who a declined link was for, and `DELETE /projects/{project_id}/invitations/{id}` now also removes a declined or expired invitation. `GET /projects/{project_id}/invitations` takes `status` more than once to match any of several statuses (for example `status=pending&status=expired&status=rejected`), and `expand=inviter` adds the creator to each invitation as `inviter`.

- [#3073](https://github.com/zitadel/nextgen/pull/3073) [`f764fd6`](https://github.com/zitadel/nextgen/commit/f764fd69f3fff15a23d46746fc03c99730207f28) - A signed-in platform user redeems an invitation link: `POST /invitations/lookup` shows the project, role and expiry, and names the inviter in `inviter` so the invited user can see who invited them without access to the inviter's account. `POST /invitations/accept` grants the invitation's role and `POST /invitations/reject` declines it. The inviter can neither accept (`inv.self_accept`) nor decline (`inv.self_reject`) their own invitation, and accepting is refused with `inv.inviter_not_admin` when the user who created the invitation no longer administers the project. Every unknown or finished token answers the same `404`. Accepting sends `invitation.accepted`, with `authz.granted` when the role is new, and declining sends `invitation.rejected`.

- [#3075](https://github.com/zitadel/nextgen/pull/3075) [`a72fa58`](https://github.com/zitadel/nextgen/commit/a72fa58b120b3bbc90f786d0bd9955ef5b7293ef) - Every issuer still answers 404 until a project can turn OAuth on. Once one can, the authorization endpoint `/oauth/<project_id>/authorize` accepts authorization code requests from registered applications and sends the browser to the login page. A request must send `state`, a code challenge must use `S256`, and OpenID Connect scopes are ignored for now. Each request records an `auth.request.created` event.

- [#2885](https://github.com/zitadel/nextgen/pull/2885) [`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c) - A release bundle's `oauth: { "enabled": true }` now takes effect: the server stores it as an OAuth settings revision, `GET /oauth_settings/{oauth_settings_id}` reads that revision back instead of answering 501, and every new revision is recorded as an `oauth_settings.created` event. On a server started with `oauth.enabled`, each primary origin the release is deployed to serves the project's RFC 8414 metadata at `/.well-known/oauth-authorization-server/oauth/<project_id>`. The console's release detail lists the pinned OAuth settings. The platform project's issuer follows `oauth.enabled` itself: the server's own platform release carries the OAuth settings, so a restart keeps them.
  
  OAuth stays on only while the deployed release carries `oauth`. `zitadel deploy` cannot send it yet and a new release does not copy it from the previous one, so deploying with the CLI turns a project's OAuth off, with no warning.

- [#2897](https://github.com/zitadel/nextgen/pull/2897) [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d) - The API reference now describes `GET /projects/{project_id}/members`, which lists everyone with a role on a project, with each person's strongest role and how they hold it, and an optional `relation` filter. It answers `501` until the list itself ships.

- [#2898](https://github.com/zitadel/nextgen/pull/2898) [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1) - The API now lists everyone with a role on a project. `GET /projects/{project_id}/members` lists each person once, with their strongest role (`viewer`, `editor` or `admin`) and every way they hold it: as an active member of the team that owns the project, which gives `admin`, through a grant to them, or through a grant to a team they belong to. Pass `relation` to list only people with at least that role; `relation=admin` gives the same people as `GET /projects/{project_id}/admins`. Expired grants and people who left a team are left out, and the list is ordered by user id and paginated with `page_token`.
  
  Both lists now show every member to every caller who may read them, with each team named. Before, a person whose access came only through a team the caller was not in was left out, so an admin added by a direct grant did not see the project's owners, and a project secret saw only people with a grant of their own. Like the authorization check, a direct user grant is listed only while that user is active.

### Patch Changes

- [#3224](https://github.com/zitadel/nextgen/pull/3224) [`106a76d`](https://github.com/zitadel/nextgen/commit/106a76d6f6aa13fe6bd5846b0c80884c151f2dfc) - The console's User schemas list shows each schema's name as text, without the schema icon beside it.

- [#3215](https://github.com/zitadel/nextgen/pull/3215) [`891ab88`](https://github.com/zitadel/nextgen/commit/891ab88b99c376f89a260a93b14e04aedac057ba) - The console calls a deactivated team inactive, in the Teams tabs, list and team detail, and titles the team's details card "Team details".

- [#3213](https://github.com/zitadel/nextgen/pull/3213) [`8c8514f`](https://github.com/zitadel/nextgen/commit/8c8514f289a6d8b1aad2089a5e177feb50305b6a) - Timestamps the API returns are now always UTC. pgx scanned Postgres `timestamptz` into the process's local time zone, and a read path that did not convert the value itself passed that zone on: running with `TZ=Europe/Berlin`, `getProjectClaimStatus` returned `claimed_at` and the claim window's `expires_at` with a `+01:00` offset instead of `Z`. The pool now scans `timestamptz` in UTC, so every read returns UTC whatever zone the server runs in. `initProjectClaim` built its `expires_at` from the clock rather than a read, and now stamps it in UTC too.

- [#3188](https://github.com/zitadel/nextgen/pull/3188) [`1ed5058`](https://github.com/zitadel/nextgen/commit/1ed50580301384f552a1ffdd7083f422883667c5) - The local server now starts on Windows, which it did not before because its SQLite location was not a valid URI for a drive path. `zitadel setup` scaffolds beside a running local server instead of renaming its `.zitadel` folder, which Windows refuses while the server holds files open, and `zitadel doctor` no longer reports a file mode Windows cannot hold.

## 0.7.0

### Minor Changes

- [#3063](https://github.com/zitadel/nextgen/pull/3063) [`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4) - `submitFlowStep` (`POST /flows/{flow_id}/submit`) is now documented to answer `400` with an error (`req.invalid`, `flow.invalid_action`, `flow.unsupported`) when it refuses a request before the step runs, as well as with the step and its `error` field. The generated clients now decode both shapes.
  
  **Breaking:** in the Go client, a submit's `200` is now `*api.FlowResponseHeaders` instead of `*api.SubmitFlowStepOK`. Its `400` is `*api.SubmitFlowStepBadRequestHeaders`, whose `Response` holds either the step (`GetFlowResponse`) or the error (`GetErrorDetails`). In `@zitadel/api`, `SubmitFlowStep400` is now a union of the step and the error: check for `step` before reading it.

- [#2901](https://github.com/zitadel/nextgen/pull/2901) [`faac989`](https://github.com/zitadel/nextgen/commit/faac989cf8b4a471d68bb0ee2b60314aa65b578a) - `POST /applications` creates or revises an application and returns each new client's secret once, and `GET /applications/{id}` returns the application at its newest revision. Each write records an `application.created` or `application.updated` event. The `Idempotency-Key` header is accepted but not used yet.

- [#2900](https://github.com/zitadel/nextgen/pull/2900) [`39ebc7f`](https://github.com/zitadel/nextgen/commit/39ebc7f5e38762340a1e28294796026d7f4356bb) - The server stores registered applications, their revisions and the credentials of their OAuth clients.

- [#3094](https://github.com/zitadel/nextgen/pull/3094) [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259) - `GET /branding` now pages like every other list: it takes `limit` and
  `page_token` and answers `{ branding: […], next_page_token }`, so a project's
  whole branding history is readable rather than its newest 100 revisions
  ([API reference](https://preview.zitadel.com/docs/reference/api/branding/listBranding)).
  `zitadel branding list` takes `--limit`, `--page-token` and `--all` with it.
  
  **Breaking:** the response of `GET /branding` is an object, no longer a bare
  array. Read the revisions from its `branding` field, and follow
  `next_page_token` for more than one page: a page holds 20 revisions unless
  `limit` asks for up to 100. In `@zitadel/api`, `listBranding` returns that
  object; use `listBranding.all(…)` for every revision. In the Go client,
  `ListBrandingResponse` is a struct with `Branding` and `NextPageToken`.
  `zitadel branding list` prints one page; pass `--all` for every revision.

- [#3050](https://github.com/zitadel/nextgen/pull/3050) [`c491222`](https://github.com/zitadel/nextgen/commit/c491222d48895057f74c82f365ef1f22492ae57b) - The console's Events screen has a Sign-ins view: one row per sign-in, with how it ended and whose account it was. Opening a sign-in shows its steps in order with the time each took, the rows of one login flow are marked together, and an unfinished sign-in reads Abandoned. Users are shown by name instead of by ID.

- [#3008](https://github.com/zitadel/nextgen/pull/3008) [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb) - The console no longer offers the platform project it signs in to as a project to choose: it is the root, with the projects beneath it. For someone who can act on it, such as a platform operator, the root's sidebar lists its screens beside Projects (Teams, Users, User schemas, Login flows, Branding, Deployments, Authentication and Events), and its Settings pages, General and Admins, head the root's Settings list. Everyone else sees Projects and Settings as before, without a project's screens in that list; choose a project to reach them. Projects, the project switcher and search leave the platform project out. Your own profile moves to the account menu, at `/account`.
  
  Writing the platform project's configuration now asks for its admin role, where another project asks for editor: adding an origin, building, creating or revoking a release, creating or rolling back a deployment, ending a preview, registering an application, and writing a variable, a schema, a flow definition, a policy, branding or an identity provider on it answer `403` with the resource's `permission_denied` to anyone granted less. A platform operator holds that role. Every other project is unchanged, including a project a self-hosted server pins with `platform.project_id`. `GET /users/me/projects` takes `exclude_platform` to leave the platform project out ([List my projects](https://preview.zitadel.com/docs/reference/api/projects)).

- [#3005](https://github.com/zitadel/nextgen/pull/3005) [`4b443a1`](https://github.com/zitadel/nextgen/commit/4b443a17c11297dcb17d613ccb70e744ff3d9009) - A project's Settings in the console now opens its own list, as Settings on Projects does: General (the project's name, origins, variables and policies) and Admins, under a heading that leads back to the project. Both Settings rows carry the same arrow. Search lists General and Admins among the project's pages.

- [#2968](https://github.com/zitadel/nextgen/pull/2968) [`e40ac5a`](https://github.com/zitadel/nextgen/commit/e40ac5ac081267db7dacbbd5ed9d27cb7c525212) - The Console's search (⌘K) now shows the best matches of every kind in one list, the selected project's first, each saying beneath its name where it is: the project, a project's site or ID, Settings or Account. It opens on your recent projects, says "Searching…" until the server answers, and names the project it searched when nothing matches.

- [#3084](https://github.com/zitadel/nextgen/pull/3084) [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1) - A deployment's targets no longer declare `expires_at`. The server never returned it; a preview's expiry is on `GET /projects/{project_id}/previews`.
  
  `zitadel deployment rollback` and the diff and lockout checks of `zitadel deploy` now read a deployment's `kind`, so a preview deployment is no longer taken for a primary one. `zitadel preview` reports each URL's expiry from its live preview.
  
  **Breaking:** in the Go client, `api.DeploymentTarget` has no `ExpiresAt` field. In `@zitadel/api`, a deployment target has only `origin`.

- [#3078](https://github.com/zitadel/nextgen/pull/3078) [`0860713`](https://github.com/zitadel/nextgen/commit/086071351ac81424f2b53e810d1173dd8389cd9e) - `GET /deployments` takes `release_id` to list the deployments of one release, in the history and in the live view. The console's release screen uses it instead of reading the project's whole deployment history.

- [#3096](https://github.com/zitadel/nextgen/pull/3096) [`3d6fba7`](https://github.com/zitadel/nextgen/commit/3d6fba7485989700f730319527f494899df6ab1a) - `GET /events` names its list `events`, as every other list names its
  resource: the page is `{ events: […], next_page_token }`
  ([API reference](https://preview.zitadel.com/docs/reference/api/events/listEvents)).
  
  **Breaking:** the events of a page were under `data`. Read them from `events`
  instead. In `@zitadel/api` the item type is `ListEvents200EventsItem`, and in
  the Go client the field is `ListEventsResponse.Events`. `zitadel event list`
  and the console read the new field, so use a CLI of this version or later
  against a server that has it.

- [#3027](https://github.com/zitadel/nextgen/pull/3027) [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7) - Events now carry `user_id`, the user they concern whoever acted, and `GET /events?user_id=…` lists what happened to one account from an index: sign-ins with rejected passwords, sessions, credentials and changes ([Events](https://preview.zitadel.com/docs/reference/api/events)). `zitadel event list --filter user_id=…` and the console's User filter read it. Events recorded before the upgrade have no `user_id`.

- [#2943](https://github.com/zitadel/nextgen/pull/2943) [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd) - Flow definitions no longer take a `status`: every flow a release pins is served, and the release alone decides which flows are live.
  
  **Breaking:** a flow definition that still sends `status` is refused. Delete the `"status"` line from each file in `.zitadel/flows/` before the next `zitadel deploy`. A `draft` flow is served as soon as a release pins it, including a release deployed before the upgrade, so move a draft out of `.zitadel/flows/` and deploy before upgrading if it should stay off.

- [#3107](https://github.com/zitadel/nextgen/pull/3107) [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32) - The flow operations now live under `/flows`, plural as every other collection:
  `POST /flows`, `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit`
  ([API reference](https://preview.zitadel.com/docs/reference/api/flows)).
  `/flow` keeps answering until 1.0.0, with a `Deprecation` header and a `Link`
  to that page.
  
  **Breaking:** `@zitadel/api`, the Go client, `<zitadel-login>`, the SDKs, the
  CLI and `@zitadel/testing` of this version call `/flows`, which an earlier
  server answers with `404`: upgrade a self-hosted server before the apps that
  use them. If you call the HTTP API yourself, change `/flow` to `/flows` in the
  three paths; nothing else in a request or a response changes. From 1.0.0 the
  old paths answer `404` with `req.not_found`.

- [#2983](https://github.com/zitadel/nextgen/pull/2983) [`02a415d`](https://github.com/zitadel/nextgen/commit/02a415d6dd4d53d731c6b6775d4f0c72ced7e90c) - `POST /invitations` creates a project invitation and returns its one-time link, or replaces an existing one with `replaces_invitation_id`. `GET /invitations` and `GET /invitations/{id}` read a project's invitations, and `DELETE /invitations/{id}` cancels a pending one. A project holds at most 100 pending invitations. Creating sends `invitation.created`, and cancelling or replacing sends `invitation.cancelled`. Redeeming a link (`/invitations/lookup`, `/accept`, `/reject`) still returns not implemented.

- [#2883](https://github.com/zitadel/nextgen/pull/2883) [`f6eada4`](https://github.com/zitadel/nextgen/commit/f6eada4fb23fafe1d59301afbf76cde631f01c30) - The server gains an `oauth.enabled` setting (`NEXTGEN_OAUTH_ENABLED`, off by default) that serves the OAuth 2.0 authorization server: a project's RFC 8414 metadata at `/.well-known/oauth-authorization-server/oauth/<project_id>` and its endpoints under `/oauth/<project_id>`. A project's issuer answers only once the project has OAuth enabled, which a later release adds, so every issuer answers 404 for now.

- [#2884](https://github.com/zitadel/nextgen/pull/2884) [`15afc63`](https://github.com/zitadel/nextgen/commit/15afc6395b3f0f07a0578a2235c32c371fdfd5ab) - The API contract declares a project's OAuth settings: a release bundle accepts `oauth: { "enabled": true }`, a release pointer can be of `kind: oauth`, and `GET /oauth_settings/{oauth_settings_id}` is declared with the scopes `oauth_settings.read` and `oauth_settings.write` ([docs](https://preview.zitadel.com/docs/reference/api/oauth-settings/getOAuthSettings)). The server does not store the settings yet: it refuses a bundle that carries `oauth` with `rel.invalid`, and the read operation answers `not_implemented`, until it does.

- [#3007](https://github.com/zitadel/nextgen/pull/3007) [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4) - API operation names now follow one scheme: a camelCase verb and the resource
  they act on, with no `ById` suffix, and every path parameter names its
  resource (`{schema_id}` instead of `{id}`). No URL or request changes on the
  wire ([API reference](https://preview.zitadel.com/docs/reference/api)).
  
  **Breaking:** 34 operations are renamed, and with them the `@zitadel/api`
  functions and types, the Go client's methods (`go.zitadel.com/zitadel/v5`),
  the names `zitadel api` takes and the API reference page URLs (the old pages
  redirect). `GetUserByID`, `PatchUserByID` and `DeleteUserByID` are `getUser`,
  `updateUser` and `deleteUser`; the other `…ById` reads drop the suffix;
  `getVariables` and `updateVariables` are `listVariables` and `setVariables`,
  `getDeploymentVariables` is `listDeploymentVariables`; `deleteTeam` is
  `deactivateTeam`; `patchMyUser` and `patchProject` are `updateMyUser` and
  `updateProject`; passkey registration is `createUserPasskeyRegistration` and
  `completeUserPasskeyRegistration`; the claim operations are
  `createProjectClaim`, `getProjectClaimStatus`, `completeProjectClaim` and
  `getProjectClaimWindow`; `addOrigin`, `removeOrigin`, `listPreviews` and
  `removePreview` are `addProjectOrigin`, `removeProjectOrigin`,
  `listProjectPreviews` and `removeProjectPreview`; `issueChallenge`,
  `verifyChallengeProof` and `createHandoff` are `createAuthAttemptChallenge`,
  `verifyAuthAttemptChallenge` and `createAuthAttemptHandoff`; and the writes
  that publish a revision are `publishSchema`, `publishFlowDefinition`,
  `publishBranding`, `publishIdp` and `publishApplication`. Rename the calls in
  your code; `zitadel api ls` lists the current names.

- [#2714](https://github.com/zitadel/nextgen/pull/2714) [`06d55b4`](https://github.com/zitadel/nextgen/commit/06d55b49e70b3193da5cc2bb668134772707488e) - Each server process limits concurrent password hashing, so a burst of sign-ins no longer exhausts memory or stalls other requests; by default the budget follows the container's memory limit. Tune it under `password_hasher.concurrency`. A request that finds no room within `max_wait` gets `429 Too Many Requests` with `Retry-After` and code `user.password_hashing_busy`: safe to retry, never a failed sign-in.

- [#2626](https://github.com/zitadel/nextgen/pull/2626) [`d74c989`](https://github.com/zitadel/nextgen/commit/d74c989193ff87eca616365a0d5c66d1f5c3466c) - Protect Flow API password and passkey signup with built-in PBKDF2 proof of
  work, a browser solver, single-use proofs and per-flow retry limits.
  `<zitadel-login>` solves it, and `solveSignupPow` from `@zitadel/components`
  solves it for a signup client of your own.
  
  **Breaking:** the server refuses a password signup, or a passkey registration
  that creates the user, without a proof (`403 flow.proof_invalid`).
  `<zitadel-login>` 0.5.0 and older sends none, so upgrade `@zitadel/components`,
  or the SDK that pins it, together with the server. A custom or headless signup
  client fetches the current step, solves `step.gates.signup_pow` and submits the
  result as `gate_proofs.signup_pow`, with the password or with the passkey's
  attestation.

- [#3098](https://github.com/zitadel/nextgen/pull/3098) [`7d1dfa6`](https://github.com/zitadel/nextgen/commit/7d1dfa61b17b31c576eeb114eadd9bcb1662e696) - `POST /schemas` answers with the schema it stored, `{ id, schema, metadata }`,
  as `GET /schemas/{schema_id}` returns it, so a caller no longer needs a second
  read to see what was published
  ([API reference](https://preview.zitadel.com/docs/reference/api/schemas/publishSchema)).
  The answer was `{ id }` alone; `id` is unchanged.
  
  **Breaking:** in the Go client, `PublishSchema` returns `*Schema`, and
  `CreateSchemaResponse` is gone: read `ID` from the `Schema`. In `@zitadel/api`,
  `PublishSchema201` gains the required `schema` and `metadata`, so code that
  builds one, such as a test double, must supply them.

- [#2972](https://github.com/zitadel/nextgen/pull/2972) [`8bac5fd`](https://github.com/zitadel/nextgen/commit/8bac5fde36160591dbff98e8d79be4d030484469) - `POST /search` on a console session without `project_id` now searches the newest 10 projects the person can act on ([Search](https://preview.zitadel.com/docs/reference/api/search)), and the console's search (⌘K) does so from All projects, Projects and Settings. Teams and configuration now match from the start of a name or of a word in it, no longer inside a word.

- [#3168](https://github.com/zitadel/nextgen/pull/3168) [`d2a7120`](https://github.com/zitadel/nextgen/commit/d2a7120caea4ee433f67d29616d645fc85741a42) - The server has a `seed` command, and `server --seed=false` starts without seeding. Run `migrate` and `seed` once as you deploy, and every replica starts without writing to the database. `seed` creates the platform project, imports `--user-file` users and reconciles `platform.operators`, with the master key the servers use. Without the flag, a start seeds as before.

- [#3086](https://github.com/zitadel/nextgen/pull/3086) [`a041cf6`](https://github.com/zitadel/nextgen/commit/a041cf6c66518402d43981ee76092e51365e189f) - Every request now has one server span, covering all of its middleware: a `404`, a `405` and the paths outside the API were untraced before. Each PostgreSQL query span names its verb (`SELECT`, `BEGIN`, `COMMIT`) in `db.operation.name`, and a `pgx.acquire` span appears only for a wait of a millisecond or more for a pooled connection. See [Tracing](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#tracing).

- [#2839](https://github.com/zitadel/nextgen/pull/2839) [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce) - `zitadel setup` now writes the sign-up policy, `.zitadel/policies/user.create.json`, beside the password policy. It names the challenge every password or passkey sign-up solves, Zitadel's built-in proof of work, which applies with or without the file. Deploy it like any [policy](https://preview.zitadel.com/docs/guides/deploy#policies); `POST /policies` and `zitadel policy test` take `user.create` too.

### Patch Changes

- [#3049](https://github.com/zitadel/nextgen/pull/3049) [`7d82e59`](https://github.com/zitadel/nextgen/commit/7d82e595668f8b91378959bcd12f54ceb248f0d2) - The console now always names where you are: `Platform` on the platform's screens, Projects and Settings, and `Platform / <project>` inside a project, in the top bar and in search. The project switcher lists Platform apart and checks the current entry. Going up to Projects or Settings no longer keeps the project you came from selected.

- [#2990](https://github.com/zitadel/nextgen/pull/2990) [`dfe9169`](https://github.com/zitadel/nextgen/commit/dfe9169e00c99e916c0cc60bf9cc62c892968bd8) - The console's Branding preview shows the login at a phone's width when switched to phone mode, narrower than on a desktop.

- [#3151](https://github.com/zitadel/nextgen/pull/3151) [`4bd942e`](https://github.com/zitadel/nextgen/commit/4bd942e38cc6d2f7154279a4c197354037a4eda0) - The console's pickers (the project pill, the schema picker and the Events type filter) draw a highlighted option's second line, such as a project ID, in the option's own text colour, so it stays readable on the highlight in the dark theme.

- [#2902](https://github.com/zitadel/nextgen/pull/2902) [`6cb0c1a`](https://github.com/zitadel/nextgen/commit/6cb0c1ab82432a54bf92475472bb839957d420ef) - Console detail screens share one layout: login flow, identity provider and release details now use the same header and cards as users, teams and project settings. Every header shows the screen's icon and title, with the id and created date on one line beneath it, and every card lines up its labels and values on the same column.

- [#3108](https://github.com/zitadel/nextgen/pull/3108) [`2e61fba`](https://github.com/zitadel/nextgen/commit/2e61fba8250e1e2600d09b848d7b244b89d40941) - The console's Events view picker describes the All view as "Audit events and API requests". It read "Both, in the order they happened", which no longer said which two once Sign-ins had a view of its own.

- [#3100](https://github.com/zitadel/nextgen/pull/3100) [`456d3d9`](https://github.com/zitadel/nextgen/commit/456d3d946af2083573d290ab9d6121fd504405b5) - The console's Events screen reads more like a log. Its filters are groups that fold away, and the categories, a request's status classes and how a sign-in ended are checkboxes, several at once. Each row leads with its time, as a day and a clock time to the millisecond, and the API requests view shows a request's method and operation, status and duration in columns of their own. An open event no longer covers the list: on a wide window the list ends where the event's drawer starts, so its search, Live, Refresh and Export stay in reach, and the suggestions under the search no longer open over the drawer. The drawer's sections are ruled off like the console's other drawers. A list that a user, operation or status filter leaves empty says that events recorded before the server had that filter are not matched.

- [#3004](https://github.com/zitadel/nextgen/pull/3004) [`5b75eaa`](https://github.com/zitadel/nextgen/commit/5b75eaaed0f6b80514a13113f02a156d72230d54) - The console's Logs screen is now called Events, as `GET /events` and `zitadel event list` are. Its URL, views and filters are unchanged.

- [#2989](https://github.com/zitadel/nextgen/pull/2989) [`4ecf004`](https://github.com/zitadel/nextgen/commit/4ecf00413e988557fce239821e85b2e931a6727b) - The row-menu column on the console's lists has an Actions header for screen readers.

- [#3153](https://github.com/zitadel/nextgen/pull/3153) [`19261be`](https://github.com/zitadel/nextgen/commit/19261bebe79c6c7f29df0a62d5bbe5aab9cbde54) - The console's pickers (the project pill, the schema picker and the Events type filter) are named for screen readers, and the rule between their groups is drawn but not announced. The project pill's name now carries the project it shows, as "Switch project: <name>", and the sidebar's Search button is named by its label, "Search…". A highlighted option's badge, such as the Events filter's "Only failures", draws its text in the option's own colour, so it stays readable on the highlight in the dark theme. A reopened picker no longer fills its first row until it is pointed at or arrowed through.

- [#3024](https://github.com/zitadel/nextgen/pull/3024) [`9b92c49`](https://github.com/zitadel/nextgen/commit/9b92c49f2d16ec61a5065230824f3ccb95622562) - Console: in Branding's theme menu, the hint beside a highlighted option is readable against the highlight.

- [#3167](https://github.com/zitadel/nextgen/pull/3167) [`46eeae1`](https://github.com/zitadel/nextgen/commit/46eeae170a68aa7796eaa28960184b96bc39d399) - The console's Users list shows each user as their display name over their email, without a chip naming the identifier's property, and its row menu reads View user and Delete user. The Add user form's schema picker lists each schema by name alone, and the identity hover card no longer explains `x-identifier` and `x-display`.

- [#3150](https://github.com/zitadel/nextgen/pull/3150) [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0) - Update dependencies to their latest minor and patch releases.

- [#3061](https://github.com/zitadel/nextgen/pull/3061) [`7c6fa14`](https://github.com/zitadel/nextgen/commit/7c6fa14003f4c43dcb6312f662afc3bb21b9a41c) - Events from the API (`GET /api/v1/events`) now carry `occurred_at` and `created_at` to the millisecond instead of whole seconds, so the console's sign-in timeline shows how long each step really took.

- [#3044](https://github.com/zitadel/nextgen/pull/3044) [`c53fade`](https://github.com/zitadel/nextgen/commit/c53fadeb520321da33e3a71bc0415e1f29ee95fe) - Update the server's Go dependencies, among them go-webauthn 0.18. A passkey sign-in still reports whether that sign-in verified the user, and client extension outputs nobody asked for are still accepted.

- [#3031](https://github.com/zitadel/nextgen/pull/3031) [`83b3cfb`](https://github.com/zitadel/nextgen/commit/83b3cfbfe6624a3ae0471b11293267b4388a88a8) - On Spanner, `POST /search` without `project_id` no longer fails with a 500 for a person who can act on more than five projects.

- [#3006](https://github.com/zitadel/nextgen/pull/3006) [`dea482f`](https://github.com/zitadel/nextgen/commit/dea482fe7c6778d312015c264c31068043596f9c) - A sign-in's `session.established` and `auth.token.issued` events, and the `exchangeHandoff` request that wrote them, now carry the `flow_id` of the login flow, so `GET /events?flow_id=…` returns the whole sign-in. In the console, an event of a login flow lists that flow's events in its panel, where it listed only its own request's.

- [#3052](https://github.com/zitadel/nextgen/pull/3052) [`4e5152b`](https://github.com/zitadel/nextgen/commit/4e5152be02f1cd2659aafaf3202770a7a93f5d76) - A sign-up no longer writes an `auth.check.failed` event when it checks that its email is free, so the console's Events stop showing a failed sign-in before every new account. A sign-in with an address that has no account still writes one.

- [#3012](https://github.com/zitadel/nextgen/pull/3012) [`e81ee75`](https://github.com/zitadel/nextgen/commit/e81ee75a40bb9e91f2894266c64a3b8a24d6dc5e) - An SSO sign-in's callback events (`auth.sso.*` and the callback's `request.api`) now carry the login flow's `flow_id`, so `GET /events?flow_id=…` returns the provider's answer with the rest of the sign-in.

- [#3012](https://github.com/zitadel/nextgen/pull/3012) [`e81ee75`](https://github.com/zitadel/nextgen/commit/e81ee75a40bb9e91f2894266c64a3b8a24d6dc5e) - On `auth.token.issued`, `token_id` is now the credential that made the request, as on every other event, and no longer the issued token; read the issued token from `entity_id`.

## 0.6.0

### Minor Changes

- [#2888](https://github.com/zitadel/nextgen/pull/2888) [`8f2033e`](https://github.com/zitadel/nextgen/commit/8f2033e8404f2eddbf77fd4438fdb8a5421ca950) - `POST /applications` registers an application with its OAuth clients, or revises one by slug, and `GET /applications/{id}` reads it ([docs](https://preview.zitadel.com/docs/reference/api/applications)). Both return not implemented until the server implements them.

- [#2926](https://github.com/zitadel/nextgen/pull/2926) [`2b16271`](https://github.com/zitadel/nextgen/commit/2b162714413297cfcf23108eaa7e887b50698f2c) - The console's account menu links to the documentation, opening it in a new tab. On a phone the menu opens above the account row.

- [#2966](https://github.com/zitadel/nextgen/pull/2966) [`933369f`](https://github.com/zitadel/nextgen/commit/933369fa563f9547fc4ac85fb6b97068473a02ce) - The console's Logs opens an event in a drawer over the list instead of a page of its own, so the list keeps its rows, scroll and loaded pages: the arrows in the drawer, or ↑ and ↓ (k and j), step through the rows, and an API request lists the events it caused in the order they happened. **Live** adds events recorded after the list loaded every few seconds, and **My activity** narrows the list to what the signed-in person did. The time range offers 30 minutes to 14 days and a custom range with fixed ends, read as you change it, and a row's menu reads the minutes around it. The type is chosen from the event types, several at once; **Only failures**, at the head of that list, ticks the failure types in it. Application, Device and Resource type join the filters, and the API requests narrow by status class (**Only failed requests**, at the head of its list) and by operation, which the search also takes (`createUser`). Failed events are tinted, times show milliseconds where the server records them, and **Export** copies the loaded events, saying whether it could, or downloads them as JSON or CSV.

- [#2974](https://github.com/zitadel/nextgen/pull/2974) [`1815568`](https://github.com/zitadel/nextgen/commit/18155680197e1defa78a1364166ba845ae29caad) - The console's Logs chooses its view (audit events, API requests, all) from a picker that says what each holds, and its sidebar keeps only the filters chosen from a list: time, category, and type or status. IDs, operations and the resource type go in the search, on a row of its own under the title, which shows each filter it set as a removable chip and takes a filter's name before a value (`actor:`, `resource:`, `resource_type:`, `app:`, `device:`); My activity moved from a toolbar icon into the empty search. Live shows a green dot while it reads, says under the toolbar when it last checked, and fades in the events it adds. A row's menu stays in reach while the table scrolls sideways. Rows are more compact, so more events fit on a screen.

- [#2940](https://github.com/zitadel/nextgen/pull/2940) [`c2350c9`](https://github.com/zitadel/nextgen/commit/c2350c9a0c60482326c0c57ccee3296222e7d923) - The console has a Logs screen: a project's events, newest first. Opening it swaps the sidebar for Logs' own list of views (audit events, API requests, all) and filters (time range, category, type, actor, resource, request, session, login flow), and a search field takes an ID or an event type. `GET /events` and `GET /events/{id}` now accept the console's session cookie. `GET /events` answers its filters from indexes instead of reading every event, and matches a combination no index holds over a bounded number of events per request: such a page can hold fewer events than `limit`, or none, and still carry `next_page_token` ([Events](https://preview.zitadel.com/docs/reference/api/events)). `zitadel events list` names the next page under an empty one.
  
  **Upgrading:** the migration builds seven indexes on `events`. On Postgres it builds them without blocking writes, and takes longer the more events you keep. A client that stopped at the first short or empty page of `GET /events` must follow `next_page_token` until a response has none.

- [#2906](https://github.com/zitadel/nextgen/pull/2906) [`ca9e0c6`](https://github.com/zitadel/nextgen/commit/ca9e0c68685d4860165f40b067668aa11a8dea8d) - The console keeps its sidebar and top bar on Projects and Settings. On Projects the sidebar lists Projects and Settings. The project you selected stays selected on both: the project switcher keeps naming it, and reads "All projects" only while none is selected. Settings opens its own list: Profile and, on the hosted cloud, Billing, Support and Email, under a heading that leads back to Projects. Search moves to the top of the sidebar.

- [#2951](https://github.com/zitadel/nextgen/pull/2951) [`e9ba316`](https://github.com/zitadel/nextgen/commit/e9ba3165ea7d8e0afb48ab8e0b1fdf62ff416cf0) - A console project now opens on an Overview: its name, site and ID, what its primary origins serve right now, and its latest audit events, each linking to Deployments or Logs. Overview is the first row of the project's sidebar, and the project settings' first tab is now called General.

- [#2941](https://github.com/zitadel/nextgen/pull/2941) [`52a431b`](https://github.com/zitadel/nextgen/commit/52a431b17cc3f18162623237e5467a74f5329aeb) - Opening a console screen that needs a project while none is selected now asks for the project alone: the screen's name, a search and your projects to choose from, instead of the full Projects list. Choosing one goes on to the screen you asked for.

- [#2951](https://github.com/zitadel/nextgen/pull/2951) [`e9ba316`](https://github.com/zitadel/nextgen/commit/e9ba3165ea7d8e0afb48ab8e0b1fdf62ff416cf0) - On Projects, the console's sidebar now lists a project's screens (Teams, Users, Logs and the rest) between Projects and Settings. Choosing one opens it in the project you have selected, and asks which project to open it in when none is. Searching Projects no longer reloads the screen while you type.

- [#2927](https://github.com/zitadel/nextgen/pull/2927) [`40e7bad`](https://github.com/zitadel/nextgen/commit/40e7bad45946311c3660c481b3b588e2a8349b8e) - A user's Authentication tab in the console says when the user cannot sign in because they hold no password, passkey or linked identity provider. The account's Active or Inactive status is unaffected.

- [#2982](https://github.com/zitadel/nextgen/pull/2982) [`3822be1`](https://github.com/zitadel/nextgen/commit/3822be1c22d5c262187bbf38ee0f03b3c6f0fee9) - The console's Users list has one **Add filter** menu in place of its schema and revision selects: it lists what the users can be narrowed by, then the values of the property you choose. Besides a schema and its revisions, the list can now be narrowed by status and by when a user was created.
  
  A status's dot now says what the status means, on every list and detail page: green for one in force, amber for a suspended user, red for one pending purge, grey for one that is off.
  
  The Users and Teams lists' buttons say what they add, **Add user** and **Add team**, and a sidebar row that opens a list of its own (Logs, Settings) carries an arrow.

- [#2965](https://github.com/zitadel/nextgen/pull/2965) [`180ff09`](https://github.com/zitadel/nextgen/commit/180ff090bda4c96ae14b867371082faf8843dda0) - `GET /events` filters API requests by `operation_id` and by `status_class` (`4xx` and `5xx` are the failed requests), and answers these and `entity_type` from an index, so their pages fill however many other events the project holds ([Events](https://preview.zitadel.com/docs/reference/api/events)). `zitadel events list` takes both as `--filter`. Requests recorded before the upgrade are not matched by the two new filters.
  
  **Upgrading:** the migration adds two columns and three indexes to `events`. On Postgres it builds the indexes without blocking writes, and takes longer the more events you keep.

- [#2556](https://github.com/zitadel/nextgen/pull/2556) [`94691fb`](https://github.com/zitadel/nextgen/commit/94691fb75101efb5c2ee48130c216631aa3d20be) - `zitadel deployment rollback` and the console now name the origins a rollback stops or starts serving ([Roll back a deploy](https://preview.zitadel.com/docs/guides/deploy#roll-back-a-deploy)).
  
  **Breaking:** a rollback deploys to the origins of the deployment it goes back to, not to the project's current primary origins. An origin added since then refuses sign-in until the next `zitadel deploy`, and an origin that deployment named serves its release again. `--json` lists them in `data.dropped_origins` and `data.restored_origins`, and origins the project no longer lists in `data.unserved_origins`.

- [#2930](https://github.com/zitadel/nextgen/pull/2930) [`2147c37`](https://github.com/zitadel/nextgen/commit/2147c378feade44bdaa1137e330646511dfe88a5) - The events API and webhooks describe `invitation.created`, `invitation.accepted`, `invitation.rejected` and `invitation.cancelled`. Nothing sends them until the server implements invitations.

- [#2918](https://github.com/zitadel/nextgen/pull/2918) [`db2891b`](https://github.com/zitadel/nextgen/commit/db2891b3300477986e07e2bd89a9e67b750e6c73) - `/invitations` creates, lists, reads and cancels a project's invitations, and `/invitations/lookup`, `/accept` and `/reject` redeem one by its link ([docs](https://preview.zitadel.com/docs/reference/api/invitations)). The server now stores invitations; the endpoints return not implemented until it serves them.

- [#2903](https://github.com/zitadel/nextgen/pull/2903) [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1) - The console's Projects list now reads newest first, so a project you just created heads the list instead of waiting behind `Load more`. `GET /users/me/projects` takes `order` (`desc` or `asc`, by `created_at`), and `listMyProjects()` in `@zitadel/api` accepts it; without it the list stays ordered by project ID. Send the same `order` with every `page_token`: a token used under another order is refused with `400`.

- [#2954](https://github.com/zitadel/nextgen/pull/2954) [`a35eecb`](https://github.com/zitadel/nextgen/commit/a35eecb65882caca3a9c0e2827193a04a5ac1c6b) - Platform operators (`platform.operators`) now see every project's events, including projects nobody has claimed yet: in the console's Logs, on a project's Overview, and through `GET /events` and `GET /events/{id}` ([Events](https://preview.zitadel.com/docs/reference/api/events)). The project's own secret and everyone else still see none until the claim. The Logs for the Platform project list its events too: the deployment's platform project (`platform.bootstrap_project` or `platform.project_id`) needs no claim. An enabled event export now ships every project's events, from the oldest one still retained.

- [#2933](https://github.com/zitadel/nextgen/pull/2933) [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94) - `POST /releases/{id}/revoke` now says, for each origin in a `rel.in_use` refusal, whether it serves the release as a primary origin or a preview (`details.origins[].kind`), so a client can tell a deploy or rollback from removing the preview as the step that frees it.

- [#2936](https://github.com/zitadel/nextgen/pull/2936) [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401) - Find the users, teams and configuration of a project with one request. `POST /search` takes the text someone typed and the types to look for, and answers with references (`type`, `id`, `project_id`, `title`, `subtitle`), best match first. A user matches on the start of the value they carry as `identifier` or of a part of their display name, a team on part of its name, a user schema on its title or object type, a flow definition on its name, an identity provider on its slug or display name, and any of them by its `id`. `search()` in `@zitadel/api` calls it. The Console's search (⌘K) uses it: it now finds users, user schemas, login flows and identity providers of the selected project beside teams, and opens the Users list when there are more users than it shows. It also runs actions in the selected project (Add user, Add team, Copy project ID) and opens on what you last opened from it.

- [#2687](https://github.com/zitadel/nextgen/pull/2687) [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b) - User attributes must now match their schema's `format`. Creating a user, patching one and signing up all refuse a value like `not-an-email` for a `format: email` property, with `attributes_invalid` naming the attribute, so `zitadel users create` and `users update` do too. This covers the standard JSON Schema formats, such as `email`, `uri`, `uuid`, `date` and `date-time`. Any other format, such as `phone`, stays a label.
  
  **Breaking:** values stored before this change get no exception. A patch to a user holding a value that fails its `format` is refused until the same request corrects it, and a stored identifier that fails its `format` no longer signs in or starts recovery. Correct such values through `PATCH /users/{id}` or `zitadel users update`.
  
  In a login flow, a blank optional field with a format counts as unset, and a `date-time` field gets a date and time input.
  
  A `--user-file` document that creates a user with a bad value now stops the server from starting.

- [#2688](https://github.com/zitadel/nextgen/pull/2688) [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824) - Find a user by the start of the value they carry as `identifier`: `POST /users/query` and `zitadel users list --filter` accept `identifier` with the new `starts_with` operation, and the Console's Users list has a search field that uses it across every page. The match ignores case, is answered from an index, and returns the users ordered by identifier. A filter value containing a NUL byte or invalid UTF-8 now answers 400 on any text filter.

- [#2957](https://github.com/zitadel/nextgen/pull/2957) [`fbb6680`](https://github.com/zitadel/nextgen/commit/fbb66804cec65e2ee87ae43ae7693b9a57570f93) - `variable resolve` now takes an optional deployment id, so `zitadel variable resolve dep_...` shows the variables that deployment froze, live or not. Without it the command reads the live deployment as before. A deployment id together with `--origin` is refused, since the id already says which deployment to read.

### Patch Changes

- [#2905](https://github.com/zitadel/nextgen/pull/2905) [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e) - A value the API spec refuses by pattern (an ID, a slug, a URL, a colour or a font stack) is now refused in plain words that say what a valid value looks like, in place of a raw regex.

- [#2917](https://github.com/zitadel/nextgen/pull/2917) [`a886e61`](https://github.com/zitadel/nextgen/commit/a886e611089d469bae832a6cc8186c31749ba8bc) - `deployment get`, `deployment rollback`, `deployment create --release`, `release revoke`, and the generated `users`, `sessions` and `release` commands that take an id, now refuse a value that is not the kind of id they take, such as a release id given to `deployment rollback`, before they ask for confirmation or call the server. Surrounding whitespace around an id is trimmed, including for `claim --challenge-id`, and a value that is not a valid id is refused with a message saying what one looks like.

- [#2950](https://github.com/zitadel/nextgen/pull/2950) [`227a81f`](https://github.com/zitadel/nextgen/commit/227a81f80846da656c2efd8dd16bc69135903042) - The console's sidebar shows which way you went when its list changes: opening Settings or Logs slides their list in from the right, and going back slides the previous list in from the left. With reduced motion turned on, the list changes without moving.

- [#2969](https://github.com/zitadel/nextgen/pull/2969) [`4dbe7cb`](https://github.com/zitadel/nextgen/commit/4dbe7cbc768b28ddc45df587a2c4293e2522d8b1) - The console's sidebar rows are 36px tall with more room around their icons and labels, so the list reads less cramped. The project switcher matches them, and the collapsed icon rail is 56px wide so nothing shifts when the sidebar collapses.

- [#2910](https://github.com/zitadel/nextgen/pull/2910) [`e86a545`](https://github.com/zitadel/nextgen/commit/e86a54590828730f3bf5d66fc010e486cc8a0b8e) - The console tells the browser which theme it is drawn in (`color-scheme`, `theme-color` and the page's root background). A browser that draws around the page, such as Safari's toolbar or a pane that embeds the console, now matches the light or dark theme in use instead of showing white.

- [#2962](https://github.com/zitadel/nextgen/pull/2962) [`540f2d3`](https://github.com/zitadel/nextgen/commit/540f2d3bbbf26e12ea5f24b44d673752d168ea52) - `POST /sessions` now creates a session only in the project of the secret that calls it. A `project_id` naming any other project is refused with `403 proj.mismatch`, and no session, session token or audit event is written. Before this, any project secret could create an anonymous session in another project, receive a session token for it and write `session.established` and `auth.token.issued` events into that project's audit log.

- [#2959](https://github.com/zitadel/nextgen/pull/2959) [`c7219b7`](https://github.com/zitadel/nextgen/commit/c7219b7e95b0b7221df218e584853b7d52d4bbcb) - Deactivating a user now ends the access their direct grants give them on their next request, including through sessions they already hold, and `GET /projects/{project_id}/admins` stops listing them. Before, only the access they had through teams ended.

- [#2952](https://github.com/zitadel/nextgen/pull/2952) [`f1f54c7`](https://github.com/zitadel/nextgen/commit/f1f54c74f185d1538dcbadff557e3a10b34470a6) - `server.idle_timeout` sets how long the server keeps an idle connection open (`0` never closes one), so a reverse proxy's `POST` no longer ends as a 502 on a connection the server just closed. A request audit event that a retry finds already stored is no longer logged as dropped, and `events.request.flush_wait` writes it before the response ends.

- [#2395](https://github.com/zitadel/nextgen/pull/2395) [`f4cfc9e`](https://github.com/zitadel/nextgen/commit/f4cfc9ee0d4d7895ca43dca62e860456f7b918ad) - The login identifier step no longer slows down as a project gains users. On SQLite it took over 10 seconds with 10,000 users and did not finish above about 20,000; it now stays under a millisecond. Deleting a user in a large project is faster too. On Postgres the upgrade rebuilds the users and user attributes tables in one transaction, which blocks reads and writes of users while it runs.

- [#2726](https://github.com/zitadel/nextgen/pull/2726) [`e741248`](https://github.com/zitadel/nextgen/commit/e741248d1f4447ecda85c05395d209a011946bed) - On a user schema's root or a property, a key JSON Schema does not define, such as a misspelt `minimumLength`, or an `x-` key Zitadel does not define, is now refused instead of silently constraining nothing. `zitadel deploy --dry-run` and `zitadel doctor` report it before upload, naming the schema, the property and the key.

## 0.5.0

### Minor Changes

- [#2570](https://github.com/zitadel/nextgen/pull/2570) [`6dc824b`](https://github.com/zitadel/nextgen/commit/6dc824bdd5e8745322fe95a6aadc6c7408a18c90) - In the console, the Users list's revision filter picks one schema revision, or `Older revisions` for every user not yet on the newest. Its `Latest only` choice is gone: pick the newest revision instead, and a link carrying `revision=latest` opens the schema's whole list. The revision menu there and on a schema's detail page shows each revision the same way: a shortened id, its creation time, and `Latest` and `In use` badges. An older revision no longer carries a note and migration-guide link under Field definitions; its badges say where it stands. Ids that do not fit their slot are cut in the middle, keeping their start and the end that tells them apart (`user_0…PQFJA0`, `https://part…/v2/profile.schema.json`): in id columns, the revision pickers, a schema's id under its title, and a user's revision box.

- [#2731](https://github.com/zitadel/nextgen/pull/2731) [`c2c8454`](https://github.com/zitadel/nextgen/commit/c2c84543ae6e3f3e53dd1eeb9b30daeb80f32c72) - The console's user page now says when a newer schema revision is available, and lets you move that user to any revision of their schema, asking only for the values the move needs. See [Migrate users between schema revisions](https://preview.zitadel.com/docs/guides/migrate-user-schema).

- [#2686](https://github.com/zitadel/nextgen/pull/2686) [`bb83d04`](https://github.com/zitadel/nextgen/commit/bb83d04fe20ba045e49350b4adbcc128b80bbbff) - The console's Add user and user edit forms now build their controls from the whole user schema, including nested objects, arrays, nullable types and enums. Rules show as help and errors on the affected field. A property no control can write points to the CLI or API. The identifier is marked, labels name their API property on hover, and objects can be collapsed.

- [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a) - **Breaking:** `targets` on `POST /deployments` is `"primary"` or a list of preview URLs. `["primary"]`, which CLIs and test kits released before this send, still deploys to every primary origin until 1.0.0, and its answer carries a `Deprecation` header.
  
  **Breaking:** a `--dry-run --json` from `zitadel deploy` and `zitadel deployment create` prints `data.targets` as the request sends it: `"primary"`, not `["primary"]`.

- [#2679](https://github.com/zitadel/nextgen/pull/2679) [`c2b79af`](https://github.com/zitadel/nextgen/commit/c2b79aff3172dab6158fe1ebe701a02e9932fa65) - A project secret can no longer read a granted platform user's profile through the grants API, and a project that has not been claimed can no longer grant platform users or teams.
  
  **Breaking:** `expand=principal` on `GET /grants/{id}` and `POST /grants/query` now answers 403 `user.permission_denied` unless the caller can read the platform project. `POST /grants` on a project that has not been claimed answers 403 `grant.project_unclaimed`; claim the project first.

- [#2534](https://github.com/zitadel/nextgen/pull/2534) [`ec3c199`](https://github.com/zitadel/nextgen/commit/ec3c199bad6d467e3f36712ab440ed42f8c740fb) - The server writes an `api error` log line for every error it answers. That includes a sign-in step it refuses (for example a wrong password, a rejected passkey or a failed external sign-in), a refusal with its own response body, a path or method no operation serves, and the external sign-in callback. Each line carries the error's cause and the place it was raised, and shares the `request_id` of the request's `request served` line, which holds the status. Values a user submitted, such as an email or a pasted client secret, are left out of these lines.

- [#2533](https://github.com/zitadel/nextgen/pull/2533) [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db) - A login flow now chooses whether `<zitadel-login>` switches between sign-in and sign-up on its own, except on a step offering a provider that creates users, and `{ "purpose": "register" }` alone moves to another purpose. `zitadel deploy --dry-run` warns about a switch left out ([flows and schemas](https://preview.zitadel.com/docs/concepts/flows-and-schemas)).
  
  **Breaking:** a flow definition read back through the API (`GET` and list) leaves out a transition's `target` when the transition only names a `purpose`, and a client generated from an earlier API spec fails to read it because it requires `target`. Upgrade `@zitadel/api`, or regenerate your client from the new spec, before deploying a flow that uses the short form. A transition's `target` may no longer be `""`: leave it out instead.

- [#2554](https://github.com/zitadel/nextgen/pull/2554) [`6b49566`](https://github.com/zitadel/nextgen/commit/6b4956600d7a3fe03ae3bbf27082eccd15985f47) - A request is served only what its release pins: a flow, user schema, identity provider, branding, or policy the release leaves out is not served, and a request with no release answers `rel.not_deployed`. `setUserPassword` applies the password policy of the release that serves the caller's `Origin`, so a frontend on a preview URL gets that preview's policy; the console's own origin and a caller with no `Origin` get the project's newest primary deployment. `createAuthAttempt` always follows the newest primary deployment. With no primary deployment both answer `409` with `rel.no_default`. A release that pins no flow answers `flowdef.not_found` saying so, `zitadel deploy` warns that such a release strands every existing user, and the console's project page shows the password policy the primary origins' release pins rather than the newest published one.
  
  **Breaking:** publishing a flow, schema, identity provider, branding, or policy no longer changes sign-in or `setUserPassword` until a release that pins it is deployed. That includes a project the test kit starts: what a test publishes after `startZitadel` applies once a release that pins it is deployed.

- [#2552](https://github.com/zitadel/nextgen/pull/2552) [`a79bc7e`](https://github.com/zitadel/nextgen/commit/a79bc7eed1b624e90fc865a833380ab9398d8ff0) - **Breaking:** `POST /flow` is served the project's newest primary deployment, not the newest revisions, when there is one and the request has no `Origin`. The same holds for a request from an origin the project does not list but the server lets in anyway, such as a loopback origin like `http://localhost:3000` or a console origin like `https://console.example.com`, when nothing is deployed to that origin. That deployment stays live whatever the project lists, so its release cannot be revoked.

- [#2553](https://github.com/zitadel/nextgen/pull/2553) [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121) - A sign-in runs only what is deployed. `zitadel origin rm` warns that a project with no origins admits no origin except a loopback origin, and the test kit deploys the bootstrapped release to its primary origins, which default to a loopback origin. `zitadel setup --dev-port` deploys the release the old port ran to the new one, and `zitadel doctor --fix` does the same for the issuer it makes primary, or says to deploy. `<zitadel-login>` says to deploy when it cannot start a flow because nothing is deployed.
  
  **Breaking:** a project with no origins no longer serves a flow to an arbitrary host. A flow with no `Origin`, or from a console origin the project does not list, needs a primary deployment and otherwise answers `rel.no_default`. A listed origin or a live preview with nothing deployed answers `rel.not_deployed`, and so does a primary origin added since the last deploy. A loopback origin the project does not list is no longer served the newest primary deployment: it answers `rel.not_deployed` until it is added as a primary origin and deployed to. The test kit registers `appOrigins` as primary origins, so each must be an exact URL; a wildcard pattern is refused.

- [#2689](https://github.com/zitadel/nextgen/pull/2689) [`0aff39f`](https://github.com/zitadel/nextgen/commit/0aff39f917f89d85e0f500147a3a6072ccbde400) - Serve the OpenAPI document this binary was built from at `GET /api/v1/openapi.json`, with no authentication, so clients and agents can read the contract of a specific deployment.

- [#2821](https://github.com/zitadel/nextgen/pull/2821) [`6885a0e`](https://github.com/zitadel/nextgen/commit/6885a0eea2a4296f9d957c519a5feecbc9622a69) - `PATCH /users/{user_id}` takes `dry_run` in its body to check an update or schema migration without changing anything, and `zitadel users update --dry-run` asks the server the same question. See [Migrate users between schema revisions](https://preview.zitadel.com/docs/guides/migrate-user-schema).
  
  **Breaking:** `zitadel users update --dry-run` now calls the server, so it needs a server and a credential. A failure inside an array item now names the item in `details.details.fields`, such as `attributes.phones.0.fax` instead of `attributes.phones`, so match those names by prefix.

### Patch Changes

- [#2454](https://github.com/zitadel/nextgen/pull/2454) [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b) - The API reference explains each operation for developers new to Zitadel: where
  each required ID comes from, what else a call changes, and how to recover from
  a refusal, in short sentences with consistent terms. An operation it names
  carries its method and path, such as `createRelease` (`POST /releases`). The `@zitadel/api` JSDoc
  and the `zitadel` CLI's flag help, which come from the same descriptions,
  follow.

- [#2614](https://github.com/zitadel/nextgen/pull/2614) [`e562907`](https://github.com/zitadel/nextgen/commit/e5629070aabf1df50ed541736f8e7ce53e850766) - The console shows a failed action's whole error message instead of cutting it off after one line, so the reason and the next step stay readable, for example when deleting a project's last owner is refused.

- [#2820](https://github.com/zitadel/nextgen/pull/2820) [`c5eb07b`](https://github.com/zitadel/nextgen/commit/c5eb07b33b2239ab4cca0b1903e0b3316b409358) - The console now shows the Zitadel favicon on self-hosted servers, which used to serve none: it linked files only the hosted cloud provides.

- [#2845](https://github.com/zitadel/nextgen/pull/2845) [`43d2a8d`](https://github.com/zitadel/nextgen/commit/43d2a8d6c5533872a5dbb0c3d8eb774bd8db2106) - The console's project page no longer shows a warning when the password policy's minimum length is under 15 characters: it states the rules the policy sets without grading them.

- [#2814](https://github.com/zitadel/nextgen/pull/2814) [`f417309`](https://github.com/zitadel/nextgen/commit/f4173093cc23e33be1084b87f964d18ab330b00c) - The console's team details label the team's name "Team name", matching the rest of the console.

- [#2675](https://github.com/zitadel/nextgen/pull/2675) [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560) - `<zitadel-login>`'s error for an unknown `flow-name`, the `@zitadel/components` and `@zitadel/config` READMEs and the branding API reference now name `zitadel deploy` instead of the removed `zitadel apply` and `zitadel plan`.

- [#2597](https://github.com/zitadel/nextgen/pull/2597) [`9b687fe`](https://github.com/zitadel/nextgen/commit/9b687fe88342b80349bea5fecfdce94044fa1799) - `zitadel deploy` now prints which schema or flow the server rejected and why, instead of only `release: invalid`. A schema that fails the meta-schema names the failing property path and keyword. The `warn/password-without-identifier` warning no longer fires for a password step reached through an SSO email collision, so the scaffolded flow deploys without a false `sso-conflict` warning.

- [#2693](https://github.com/zitadel/nextgen/pull/2693) [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede) - Update dependencies that have published security advisories. `@zitadel/cli` now
  requires `undici` 7.30.1 or later, which fixes TLS certificate validation being
  skipped, cache poisoning across redirects and several denial-of-service bugs.
  `@zitadel/cli`, `@zitadel/api` and `@zitadel/config` require `zod` 4.6.6 or
  later, which stops oversized collections from exhausting memory during
  validation. The console embedded in the server picks up the `seroval` and `zod`
  fixes.

- [#2272](https://github.com/zitadel/nextgen/pull/2272) [`45c5abe`](https://github.com/zitadel/nextgen/commit/45c5abe88704a97550628122135d6db0980bfd1e) - The session exchange's `sess.invalid_ttl` error reports `ttl` and `max_ttl` with their fractional seconds, instead of rounding them down to the second or writing an empty `P` below one second.

- [#2716](https://github.com/zitadel/nextgen/pull/2716) [`8feb3ec`](https://github.com/zitadel/nextgen/commit/8feb3ec225889edccb33b812c5e32bd85573bb93) - When an identity provider refuses the code exchange, the server log now includes the provider's `error_description`, for example `invalid client_id / client_secret` for a wrong client secret.

- [#2598](https://github.com/zitadel/nextgen/pull/2598) [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd) - An SSO sign-in whose provider account is linked to a user of a schema the flow does not serve now ends with `flow.sso_user_schema_mismatch` instead of `flow.restart_required`. `<zitadel-login>` shows "This account can't sign in with this provider. Please try another way to sign in, or contact your administrator." in English, Italian and German, rather than asking the visitor to start again, which could never succeed.

## 0.4.0

### Minor Changes

- [#2359](https://github.com/zitadel/nextgen/pull/2359) [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a) - The SDKs, the login components, the console and the `zitadel` CLI now call the API under `/api/v1`, where the server serves it. `@zitadel/api`'s client puts `/api/v1` after the proxy path or server origin it is given, and keeps a single prefix when the origin already ends in it. `zitadel api` takes a path with or without the prefix and shows the full URL with it. A call the server knows no operation for now says the server may be older than the client.
  
  **Breaking:** clients from this release need a server that serves `/api/v1`, so upgrade a self-hosted server before the apps that call it. In a single-page app set up by an earlier `zitadel setup`, run `zitadel doctor --fix`: the dev proxy it wrote adds the project secret only to the old path of the session exchange, so sign-in fails until it is updated, and `zitadel doctor` now fails on it. A production proxy you wrote for a single-page app must add the project secret to `POST /api/v1/sessions/exchange`. Until 1.0.0 the server also answers every operation at its old path, with a `Deprecation` header.

- [#2335](https://github.com/zitadel/nextgen/pull/2335) [`02677c2`](https://github.com/zitadel/nextgen/commit/02677c2658d7287e88af9c35b03235f57492a396) - The console's release detail shows a pinned policy revision: a Policies group with the policy's settings summarised above the document the CLI publishes.

- [#2447](https://github.com/zitadel/nextgen/pull/2447) [`3f4da33`](https://github.com/zitadel/nextgen/commit/3f4da3399a755ee7c39430844bbba598ffe00c79) - The user schema screen lists every revision of the schema, newest first and marked latest, and opens any of them read-only. An older revision says that users stay on the revision they were created on until they are migrated, and links the [migration guide](https://preview.zitadel.com/docs/guides/migrate-user-schema).

- [#2398](https://github.com/zitadel/nextgen/pull/2398) [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10) - Deleting a user who is the last active member of a project's owning team now fails with `409 proj.last_owner` and changes nothing. The message names the projects and says to add another member to that team, then retry. `details.details.project_ids` lists the same ids. Admin grants stay freely revocable, suspending or deactivating a user is still allowed, and a project whose owning team already has no active member is left alone.

- [#2469](https://github.com/zitadel/nextgen/pull/2469) [`3b43b2c`](https://github.com/zitadel/nextgen/commit/3b43b2c3956fb4514cc5fde29bc9fe31bf0a493d) - The platform project is now deployed like any project: console sign-in is served a release of the configuration the server ships, including the recommended password policy (at least 15 characters, as `zitadel setup` writes), and a new server version's defaults reach the console on its first start.
  
  **Breaking:** the console signs in only at `server.public_base` (or a loopback address), and new console passwords need at least 15 characters. Set `server.public_base` to the address you use. Configuration set on the platform project through the API no longer applies: every start deploys what the server ships.

- [#2477](https://github.com/zitadel/nextgen/pull/2477) [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b) - `POST /teams/query` now accepts an omitted `project_id` and defaults to the credential's project, matching `POST /users/query`; explicit project IDs still use the existing authorization checks.

- [#2480](https://github.com/zitadel/nextgen/pull/2480) [`2cd409d`](https://github.com/zitadel/nextgen/commit/2cd409d650e7ed792a768ff3ecf831518a4476ef) - The server prevents other sites from framing its pages, blocks MIME sniffing, limits referrers, and disables camera, microphone and geolocation while preserving passkeys and clipboard use. The console restricts scripts with Content-Security-Policy and logs violations through `/csp-report`. The hosted website and docs enforce script hashes, their 404 pages included.

- [#2358](https://github.com/zitadel/nextgen/pull/2358) [`aa38122`](https://github.com/zitadel/nextgen/commit/aa3812211a789227b55fe276ff0fdc9e729ae8c8) - The server now answers the API under `/api/v1` (`POST /api/v1/projects`, `GET /api/v1/users/me`), so a proxy, firewall or rate limit in front of it can select API traffic by one prefix. The console, the IdP callbacks and the health probes `/livez` and `/readyz` stay at the root. Until 1.0.0 the server also answers every operation at its path without the prefix, and those responses carry a `Deprecation` header and a `Link` to the docs on the base URL: move clients that still call them to `/api/v1`, since 1.0.0 drops them.

- [#2462](https://github.com/zitadel/nextgen/pull/2462) [`ff2f926`](https://github.com/zitadel/nextgen/commit/ff2f9266979a6882117a469ef2fbdd919f523655) - `server.console_origins` (`NEXTGEN_SERVER_CONSOLE_ORIGINS`) names more origins the console is reached at, beside `server.public_base`'s, and the console previews a project's login from each of them. On the hosted cloud, a preview's console now works on its deployment URL as well as on its branch alias.

- [#2488](https://github.com/zitadel/nextgen/pull/2488) [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da) - The session cookie is now `__Host-zitadel_session`, which a browser accepts only from Zitadel's own host over https, so another site under the same domain can no longer plant a session. On `http://localhost` it is `zitadel_session`, so sign-in keeps working in Safari. An app's own, behind a server SDK or dev proxy, adds `_<project id>`.
  
  **Breaking:** every browser signs in again: cookies named `__nextgen_session` are no longer read. Update the server, the server SDKs, the CLI and `@zitadel/testing` together; an SDK from before this release keeps no session with this server, nor the other way round. In `@zitadel/testing`, `SESSION_COOKIE_NAME` is `__Host-zitadel_session`, and `sessionCookieName(projectId, url)` and the new `browserSessionCookieName(url)` name the cookies for the app's URL. `zitadel doctor` fails on the dev proxy of a single-page app set up before this release until `zitadel doctor --fix` updates it.

### Patch Changes

- [#2437](https://github.com/zitadel/nextgen/pull/2437) [`8680159`](https://github.com/zitadel/nextgen/commit/8680159e6e483f92119ab3a32cd053c184d85db4) - Project settings lists everyone with admin access to the project and how each holds it: as a member of the owning team, through a grant to a team they are in, or through a grant of their own. The person who claimed the project appears through the owning team. Removing a grant from someone who also has team access says they keep it.

- [#2474](https://github.com/zitadel/nextgen/pull/2474) [`01ed930`](https://github.com/zitadel/nextgen/commit/01ed930a5a31665d01ad1190944535b56e63e6ae) - The console's sign-in page says what the console is: where you manage your Zitadel projects. It also says that your app's users sign in through your app, not there.

- [#2529](https://github.com/zitadel/nextgen/pull/2529) [`7541fd7`](https://github.com/zitadel/nextgen/commit/7541fd79059226e1b13b0a040972bf3513dfbd88) - The console's user detail screen now counts and dates every passkey a user has registered, not only those on the first page.

- [#2448](https://github.com/zitadel/nextgen/pull/2448) [`3dd0da3`](https://github.com/zitadel/nextgen/commit/3dd0da3ff84c0b0739982625924e1ba5897d2783) - The console's Users list shows the schema revision each user is on and narrows the list to one schema and to its latest or older revisions, or to one revision.

- [#2551](https://github.com/zitadel/nextgen/pull/2551) [`d1fe7aa`](https://github.com/zitadel/nextgen/commit/d1fe7aae9db9b1635754f947942a017c6c4e244b) - Event webhook and stdout sinks no longer miss an event whose write commits after a later one, and paging `GET /events?order=asc` forward no longer skips it.

- [#2499](https://github.com/zitadel/nextgen/pull/2499) [`f34a0a5`](https://github.com/zitadel/nextgen/commit/f34a0a58fa0694f34d0b0ad09a2593d405a112bd) - Prevent PostgreSQL migration deadlocks when multiple servers start while an index is being built concurrently.

- [#2475](https://github.com/zitadel/nextgen/pull/2475) [`d1ab5d2`](https://github.com/zitadel/nextgen/commit/d1ab5d27431bb966b166b25cabd5b8f00295283a) - The API document names its session cookie's security scheme `sessionCookie` instead of `nextgenSession`, as the [API reference](https://preview.zitadel.com/docs/reference/api) now shows it. The id never goes over the wire; a client you generate from the document gets the new name, such as `SessionCookie` for `NextgenSession`.

## 0.3.0

### Minor Changes

- [#2337](https://github.com/zitadel/nextgen/pull/2337) [`4e481af`](https://github.com/zitadel/nextgen/commit/4e481af1edbf89059933f02672fca816eae46e85) - The server's API request metrics (`ogen.server.request_count`, `ogen.server.errors_count`, `ogen.server.duration`) now carry only the operation, method, route template and status code, so a request path with an id in it can no longer become a time series of its own. The configuration guide gains a Metrics section that lists every instrument the server reports through `instrumentation.metric`, with its attributes and their values, and documents the bound every instrument already had: at most 2000 series, past which new attribute combinations are counted on one series marked `otel.metric.overflow=true`. That bound is now covered by a test.

- [#2365](https://github.com/zitadel/nextgen/pull/2365) [`556ace1`](https://github.com/zitadel/nextgen/commit/556ace10de72ce2166a5f77c876892fefaeb64fd) - The Console's project page has an Overview tab and an Admins tab. Overview holds the project's name, its origins and its variables and secrets: origins can be added, edited and removed from the page, and variables are listed with the value each kind holds, a secret showing only that it is configured. Admins moves to its own tab. The projects list's row menu opens the page as "View project".

- [#2390](https://github.com/zitadel/nextgen/pull/2390) [`4068176`](https://github.com/zitadel/nextgen/commit/40681768008ae6b4f8a06a5ca69fb6480fb09836) - The console's project page shows the project's password policy: the minimum length and the password history in force, with a warning when the minimum is under the recommended 15 characters.

- [#2338](https://github.com/zitadel/nextgen/pull/2338) [`4cd4d57`](https://github.com/zitadel/nextgen/commit/4cd4d57c3ca429b96103e65e471caa5ce69774c9) - The server now measures its database work: `db.client.operation.duration` times every storage statement, labelled with the database and the statement method that issued it, and `db.client.connection.count` and `db.client.connection.max` report the PostgreSQL and SQLite connection pools by state. Both are listed in the configuration guide's Metrics section.

- [#2397](https://github.com/zitadel/nextgen/pull/2397) [`a6fb3ce`](https://github.com/zitadel/nextgen/commit/a6fb3ce19cc3b2c85da97c111bc9199313507722) - A server that runs only while it serves a request, such as a Vercel function, can now leave the purge of expired audit events to a scheduler outside it. Set `events.retention.trigger_secret` to at least 16 characters: the server then stops its hourly purge and runs one each time `/cron/events-retention` is called with the secret as a bearer token. Without the setting, the server purges hourly as before.

- [#2129](https://github.com/zitadel/nextgen/pull/2129) [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3) - `POST /users/query` can find the users still on an older revision of a schema. The new `schema_object_type` filter field matches the object type every revision of a schema shares, with `equals`, `not_equals` and `contains`, and `schema` now accepts `not_equals`, so `schema_object_type` `equals` a type together with `schema` `not_equals` its newest revision lists the users left to migrate. `zitadel users list --filter` accepts `schema_object_type`.

- [#2350](https://github.com/zitadel/nextgen/pull/2350) [`1ddde86`](https://github.com/zitadel/nextgen/commit/1ddde8646ef7eb7b15df65c0d1ec1e47408c78e0) - `POST /policies/evaluate` evaluates an operation's policy as a dry run: it takes a config, the operation's input (for the password policy, the password itself) and the facts the operation would look up (`self_service`, `history_matches`), and answers whether the operation would go ahead. A refusal carries the error code and violations the live operation answers with, such as `user.password_policy_violation` with `{"min_length": 12}` or `user.password_empty`, because the server runs the password set's own check, NFC normalization and the 64-character cap included. Nothing is read from or stored in the project; an invalid config is refused with `pol.invalid`, as on publish.

- [#2129](https://github.com/zitadel/nextgen/pull/2129) [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3) - `GET /schemas` accepts `expand=in_use`, which adds `metadata.in_use` to each listed revision: whether any user of the project is on it. The flag is absent unless asked for, and needs read on the whole project, plus `user.read` for a token. Users are now indexed by schema, so the check and the `schema` filter on `POST /users/query` no longer read every user of the project.

- [#2339](https://github.com/zitadel/nextgen/pull/2339) [`b31e6f5`](https://github.com/zitadel/nextgen/commit/b31e6f512438337d475a83b57f76a76ea5edc30f) - The server now measures its authentication and audit paths: how long validating a bearer credential takes and whether it was valid, revoked, invalid or failed; how often token records are checked and found active or revoked; how long verifying a password takes and whether it matched, matched and was rehashed, or did not match, for sign-ins and for the comparisons against remembered passwords on a password change; the outcome of every authentication proof by kind of check; how long resolving an encryption key not in the cache takes, by the key that wraps it; where every flow start, submit and render left the flow; and how long audit inserts take, with the events written counted per type. The Metrics section of the configuration guide lists each instrument with its attributes and values.

- [#2365](https://github.com/zitadel/nextgen/pull/2365) [`556ace1`](https://github.com/zitadel/nextgen/commit/556ace10de72ce2166a5f77c876892fefaeb64fd) - `POST /projects/{id}/origins`, `POST /projects/{id}/origins/remove`, `GET /variables` and `GET /variables/{name}` accept a Console session cookie as the signed-in user, like the other project management operations, so the Console can manage a project's origins and show its variables. Variable writes still take the project secret. The policy reads (`GET /policies`, `GET /policies/{id}`, `GET /policies/{id}/revisions` and `GET /policies/revisions/{id}`) accept the session too, so the Console can show a project's password policy and a release's pinned policy revision; publishing still takes the secret.

### Patch Changes

- [#2435](https://github.com/zitadel/nextgen/pull/2435) [`a15def4`](https://github.com/zitadel/nextgen/commit/a15def481126056232449373a4135a4e8eb923cc) - The console's project page takes the detail-page rhythm the Teams page has: 24px under the tab row on both tabs, a card titled Details, and the secondary button for its small actions.

- [#2438](https://github.com/zitadel/nextgen/pull/2438) [`76a5874`](https://github.com/zitadel/nextgen/commit/76a5874b7f5597809294d76f99b1f7b2a43356f0) - Deleting a user (`DELETE /users/{user_id}`) now revokes every grant the user held, on any project, in the same transaction, and records an `authz.revoked` event for each one on that grant's project. Before, the grants stayed behind and kept appearing in the grants query with only the user's id.

- [#2419](https://github.com/zitadel/nextgen/pull/2419) [`79720d6`](https://github.com/zitadel/nextgen/commit/79720d62236427375e74831a67ff2ea62dd0d701) - The server no longer hangs on a JWK set that contains a crafted RSA key (go-jose 4.1.6, GHSA-mgcc-cww5-fp2q).

- [#1468](https://github.com/zitadel/nextgen/pull/1468) [`a921a6a`](https://github.com/zitadel/nextgen/commit/a921a6a7589c6b59927fffa96d10fe8cef2a4c50) - Report failures to flush traces, metrics and logs when the server shuts down instead of dropping them silently, and include the trace and span ID in log lines written inside a sampled trace when `instrumentation.log.format` is not set. A failed flush now makes the server exit with code 1, also on a planned stop, for example when the OpenTelemetry collector is unreachable.

## 0.2.0

### Minor Changes

- [#2252](https://github.com/zitadel/nextgen/pull/2252) [`8c0655a`](https://github.com/zitadel/nextgen/commit/8c0655a61c3a98919db42e53086e9791b0444d6b) - Every error the API returns is now logged once, as an `api error` line with the status, the operation and the error's code, message and cause: a 5xx at `ERROR`, with its location and, when `instrumentation.log.errors.stack_trace` is on, its stack, and a 4xx at `INFO`. A handler that panics before responding now answers `500` `internal` instead of closing the connection.

- [#1650](https://github.com/zitadel/nextgen/pull/1650) [`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341) - `zitadel origin add <pattern> --kind primary|preview`, `origin list` and `origin rm` manage the origins a project serves, with the project secret ([docs](https://preview.zitadel.com/docs/reference/cli/origin/add)). A primary origin is an exact URL, and a preview wildcard on a shared host needs a literal label of your own.

- [#1803](https://github.com/zitadel/nextgen/pull/1803) [`b8fb271`](https://github.com/zitadel/nextgen/commit/b8fb271bacc623010daedf8d2b019fba5b374171) - Rework the console navigation: logo and collapse toggle in the sidebar, project and team switchers and a ⌘K search in the top bar, an account menu with theme and sign-out, and one title line per screen. Settings is your profile, with your passkeys and linked accounts, and teams gain Overview and Members tabs. `@zitadel/config/server` exports `DEFAULT_SERVER`, the CLI's default server.

- [#2248](https://github.com/zitadel/nextgen/pull/2248) [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87) - The console's ⌘K search, Projects list and project switcher now find a project by name on the server, however many you can act on: `GET /users/me/projects` takes `name_contains`, and `listMyProjects()` in `@zitadel/api` accepts it. A project's Admins section no longer says your access comes from the owning team when it cannot tell.

- [#2286](https://github.com/zitadel/nextgen/pull/2286) [`69cfaa3`](https://github.com/zitadel/nextgen/commit/69cfaa32935a9f45026b27143b3a66438d93bf47) - The console's project switcher is a searchable list: type a name and press Enter to switch. It opens on the current and recent projects, then the rest by name while they fit one page, finds others on the server, and shows each project's generated mark and its site's host or ID, so same-named projects can be told apart.

- [#2291](https://github.com/zitadel/nextgen/pull/2291) [`95ee0c5`](https://github.com/zitadel/nextgen/commit/95ee0c50187946547b83822f9d5bdc0fd4554267) - Projects is now the console's home, drawn without the sidebar, which lists only the selected project's screens; a screen opened without a project asks for one. Each row shows the project's generated mark, its name above its site's host, and its ID. Beside the list is the `setup` command for a new project, below it how a project reaches production.

- [#2204](https://github.com/zitadel/nextgen/pull/2204) [`6a39340`](https://github.com/zitadel/nextgen/commit/6a39340415b906c05492cfd07e428ad8880fac87) - The console lists a project's deployments and the release each made live, with its pinned revisions and their documents, and from there deploys a release to the primary origins, redeploys or rolls back a deployment, and revokes a release no origin still serves. The release and deployment operations these screens use accept the Console session.

- [#2349](https://github.com/zitadel/nextgen/pull/2349) [`d731223`](https://github.com/zitadel/nextgen/commit/d73122392f751aa64ec2f1afae24d74fd638e69c) - The console's user schema screen now badges the property a schema signs users in with (`x-identifier`) and the properties that make up their display name (`x-display`), and the attribute labels on a user's page line up with their inputs.

- [#1852](https://github.com/zitadel/nextgen/pull/1852) [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d) - `POST /deployments/{deployment_id}/rollback` re-deploys an earlier primary deployment's release to every current primary origin, as a new deployment with `reason: rollback` ([docs](https://preview.zitadel.com/docs/reference/api/deployments/rollbackDeployment)). When nothing would change it answers `200` with the newest primary deployment, and `expected_deployment_id` guards against a racing deploy with `409` `dep.conflict`.

- [#2299](https://github.com/zitadel/nextgen/pull/2299) [`f2660b2`](https://github.com/zitadel/nextgen/commit/f2660b2d0f5008bd11da45d85866cf5fb21d2e90) - An unknown address or a failed sign-in callback now shows a page in Zitadel's design with a request ID, and the console's error screens share its layout. Programs get JSON: `404` `req.not_found`, or `405` `req.method_not_allowed` with `Allow`. `server.request_id_header` takes the request ID from a proxy's header, such as `x-vercel-id`; set it only behind a proxy that overwrites it.

- [#2276](https://github.com/zitadel/nextgen/pull/2276) [`95d7c91`](https://github.com/zitadel/nextgen/commit/95d7c910ac58836ba51a1fd629bca000d6d86401) - A deployment freezes its kind's variables when it is created, and `GET /deployments/{deployment_id}/variables` returns that set, a secret as `{"secret": true}` ([docs](https://preview.zitadel.com/docs/reference/api/deployments/getDeploymentVariables)). A release that references a name without a value for that kind is refused with `400` `dep.variables_missing`, and a rollback keeps the restored deployment's set.

- [#2236](https://github.com/zitadel/nextgen/pull/2236) [`dcc1282`](https://github.com/zitadel/nextgen/commit/dcc1282fc30ae06735cdeb627eb013e3ec35df4f) - A GitHub sign-in button in the login now shows the GitHub logo, in the button's text colour in light and dark mode; Google's logo is unchanged, and providers without a brand icon, such as custom OIDC connections, stay text-only.

- [#2231](https://github.com/zitadel/nextgen/pull/2231) [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5) - The password step of `<zitadel-login>` shows the account as a full-width chip that goes back to use another account, with an avatar generated from the typed identifier, so it never confirms an account exists; the console shows the same avatar. Custom templates get the chip as `<zl-account>`, and `<zl-avatar>` and `@zitadel/components/avatar` export the avatar for your own pages.

- [#2373](https://github.com/zitadel/nextgen/pull/2373) [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19) - `<zitadel-login>` now says why it switched between sign-in and sign-up by itself: an email without an account becomes a sign-up, with a note to fix a typo in the email field, and one with an account a sign-in; an identity provider sign-in without an account gets the same note. Flow API steps carry `purpose` and, after a switch, `notice`.
  
  **Upgrading a page or design from an earlier release:** a page that shows its own heading in place of the widget's should follow `step.purpose` from the `zitadel-flow-step` event, not step names, and a design ejected earlier shows the notice once its template renders `messages`, as the designs `zitadel branding eject` copies now do.

- [#2254](https://github.com/zitadel/nextgen/pull/2254) [`afac09f`](https://github.com/zitadel/nextgen/commit/afac09f7dd03ad9c215f5acd938aa91b693cf998) - The access log now writes one `INFO` line per request, `request served`, with its method, path without the query, operation id, status, size, duration and, inside a sampled trace, `TraceID` and `SpanID`. The `handling request` line and the `error_code` field are gone; errors are logged as `api error` lines. The IdP callback now has a server span of its own.

- [#2126](https://github.com/zitadel/nextgen/pull/2126) [`4bcb7c3`](https://github.com/zitadel/nextgen/commit/4bcb7c3a56d988929099e5c5431f705841963f92) - Where the user chooses a password, the login's password field now follows the project's password policy, its `min_length` and its `max_length` or the 64-character cap, and refuses a password outside them with the bound in the message. The fixed minimum of 8 is gone, so a project without a policy has none; sign-in steps carry no length rule.

- [#2246](https://github.com/zitadel/nextgen/pull/2246) [`ae9d6ab`](https://github.com/zitadel/nextgen/commit/ae9d6ab58abe244ce5dc80a403a440b360739652) - Name the people who run a deployment as platform operators with `platform.operators` (`NEXTGEN_PLATFORM_OPERATORS`, user ids of the platform project). An operator administers every project of the deployment, and their project list in the console is every project. Every change an operator makes is marked as such in the changed project's events. The hosted cloud makes its root admin an operator.

- [#2329](https://github.com/zitadel/nextgen/pull/2329) [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd) - `POST /releases/build` now takes operation policies under `policies`, each the body `POST /policies` takes, adds a revision only for a changed one and pins each; building them needs `policy.write` ([docs](https://preview.zitadel.com/docs/reference/api/releases/buildRelease)). A sign-in or sign-up applies the policy its release pins, none when it pins none, and the newest revision when no release resolves.

- [#2228](https://github.com/zitadel/nextgen/pull/2228) [`8e962e8`](https://github.com/zitadel/nextgen/commit/8e962e854d1e2840dbd71d420103294c1d61cbb7) - `GET /policies?project_id=…` lists a project's policies at their newest revision, `GET /policies/{policy_id}` reads one and `GET /policies/{policy_id}/revisions` pages its history; the reads also accept a console session ([docs](https://preview.zitadel.com/docs/reference/api/policies/listPolicies)). A policy's `config` is typed per operation, and a refused publish lists every failed setting or rule in `details.details.violations`.

- [#2109](https://github.com/zitadel/nextgen/pull/2109) [`ce53276`](https://github.com/zitadel/nextgen/commit/ce53276e0a5a4908dd909e54a54477e8e834dc5b) - `POST /policies?project_id=…` publishes a password policy as a new revision, with optional `min_length`, `max_length` and `history_depth`, and `GET /policies/revisions/{revision_id}` reads one back ([docs](https://preview.zitadel.com/docs/reference/api/policies/publishPolicy)). The newest revision applies the next time a password is set; existing passwords are not re-checked. The new scopes are `policy.read` and `policy.write`.

- [#1855](https://github.com/zitadel/nextgen/pull/1855) [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3) - `POST /deployments` now deploys a release to the preview URLs named in `targets`, each matching one of the project's preview patterns, and keeps each live for the request's `ttl`, an ISO-8601 duration of up to 365 days, or for 7 days ([docs](https://preview.zitadel.com/docs/reference/api/deployments/createDeployment)). A session exchange `ttl` too large to represent now answers `400` instead of wrapping around.

- [#1849](https://github.com/zitadel/nextgen/pull/1849) [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f) - `GET /projects/{project_id}/previews` lists the project's live previews, newest first, with their expiry, and `POST /projects/{project_id}/previews/remove` ends one at once. Removing a URL with no live preview answers `204` too. A removal that ends a preview is recorded in the audit stream as `preview.removed`.

- [#1508](https://github.com/zitadel/nextgen/pull/1508) [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02) - `GET /projects/{project_id}/admins` lists who can administer a project and how: through the team that owns it, an admin grant to them, or one to a team they belong to, as far as the caller may see ([docs](https://preview.zitadel.com/docs/reference/api/projects/listProjectAdmins)). `GET` and `PATCH /projects/{project_id}` now return `owning_team_id`, and the person who claimed a project during local setup is listed through its owning team.

- [#2308](https://github.com/zitadel/nextgen/pull/2308) [`bfdf226`](https://github.com/zitadel/nextgen/commit/bfdf22640561bf5fb7be2e6b3f91f659fa41b01d) - `/readyz` now answers `503` while the server's database does not answer within a second, so a load balancer stops sending it requests, and the console's System screen reads it. `/livez` still answers while the process serves HTTP; point liveness probes there, so a database outage does not restart every instance.
  
  **Breaking:** `/healthz` is removed. Move liveness probes that use it to `/livez`, and readiness probes to `/readyz`. A `zitadel` CLI or `@zitadel/testing` from an earlier release waits for `/healthz`, so it does not see a server from this release as up: update them together with the server.

- [#1651](https://github.com/zitadel/nextgen/pull/1651) [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3) - `zitadel deploy` replaces `plan` and `apply`: it builds `.zitadel/`, identity provider connections included, into one immutable release, shows its git diff against the live one, and makes it live on the project's primary origins ([guide](https://preview.zitadel.com/docs/guides/deploy)). New `release` and `deployment` commands, and their `@zitadel/api` operations, create, list, deploy, roll back and revoke releases directly; a rollback lists the revisions it restores.
  
  **Breaking:** `plan` and `apply` are removed. Use `deploy --dry-run` where you ran `plan`, and `deploy` where you ran `apply`. The generated `releases list` and `releases get` are now `release list` and `release get`, beside `release create` and `release revoke`. Add the origins your project serves with `origin add` before the first deploy — `deploy` needs at least one primary origin. A server refusal because of the state it holds (an HTTP 409) now fails every command with `E_CONFLICT` (exit 5) rather than `E_VALIDATION` (exit 3), and a target the project does not hold as an origin fails with `E_VALIDATION` rather than `E_AUTH`.
  
  **Upgrading a project set up with 0.1.0:** its app URL is registered as a preview origin only, so its first `deploy` fails with "The project has no primary origin to deploy to". Run `zitadel doctor --fix` once to make that URL primary, as `zitadel setup` now does; `zitadel doctor` warns about such a project, and `deploy` suggests the fix. To do it by hand, find the URL with `zitadel origin list`, remove it with `zitadel origin rm <url>`, add it back with `zitadel origin add <url> --kind primary`, then deploy. Adding it again without removing it fails, because the URL is already stored as a preview origin.

- [#2123](https://github.com/zitadel/nextgen/pull/2123) [`5615b0d`](https://github.com/zitadel/nextgen/commit/5615b0dc05cf641d9890eec9bbe5a4eb4eefb809) - `POST /releases/{release_id}/revoke` marks a release revoked, once: a revoked release comes back unchanged with its first `revoked_at`, and `GET /releases` and `GET /releases/{release_id}` now report it. A release that any primary origin or live preview URL still serves answers `409` with `rel.in_use`, naming each origin and the deployment that pins it. Deploying a revoked release answers `409` with `rel.revoked`.

- [#2232](https://github.com/zitadel/nextgen/pull/2232) [`82463d3`](https://github.com/zitadel/nextgen/commit/82463d3222339733a3832cd8ffa82e90f58c107b) - A sign-in that resolves to a release now uses the user schema, branding and identity provider revisions that release pins, the built-in login branding when it pins a flow but no branding, and the SSO client credentials frozen with its deployment; a sign-in with no release still uses the newest revisions and the project's current variables.

- [#2046](https://github.com/zitadel/nextgen/pull/2046) [`63ea1c1`](https://github.com/zitadel/nextgen/commit/63ea1c144be49388e604ad99b99c1b14f8efef91) - `POST /auth_attempts` and `POST /sessions/exchange` take the project from the project secret and answer `403` `proj.mismatch` when the request names another one. A handoff exchange is refused once the release its sign-in started on is revoked; an invalid or expired token still answers `400` `sess.invalid_handoff_token`.

- [#2045](https://github.com/zitadel/nextgen/pull/2045) [`37d36c1`](https://github.com/zitadel/nextgen/commit/37d36c12b7da3d503a979534eb4b93f4c709214b) - `GET /flow/{id}` and `POST /flow/{id}/submit` answer `409` `rel.revoked` once the release a sign-in started on has been revoked, and a deploy during a sign-in does not change that sign-in's steps.

- [#2307](https://github.com/zitadel/nextgen/pull/2307) [`44029c8`](https://github.com/zitadel/nextgen/commit/44029c80ce5267791f3f25014c4d9cf48b0654e0) - The server no longer serves a login page at `/ui/login/`, which could not sign anyone in; your app presents the login with `<zitadel-login>`, which `zitadel setup` adds. The server serves `/console/runtime.json` even with its own console off, so a console hosted elsewhere keeps working.
  
  **Breaking:** the `server.login_enabled` and `server.login_path` settings, and the `NEXTGEN_SERVER_LOGIN_ENABLED` and `NEXTGEN_SERVER_LOGIN_PATH` variables, are gone. The server ignores them, so remove them from your configuration at your convenience. Links to `/ui/login/` now answer 404.

- [#2253](https://github.com/zitadel/nextgen/pull/2253) [`0529137`](https://github.com/zitadel/nextgen/commit/05291373c78982cf31f8ee303101298db8ca1893) - Add an opt-in service ping: with `service_ping.enabled` (`NEXTGEN_SERVICE_PING_ENABLED=true`), the server reports its version, whether it runs self-hosted or locally (on a loopback `server.public_base`), its database dialect, operating system and CPU architecture to Vercel Web Analytics when it starts and once a day after. It never sends its address. It is off by default.

- [#2392](https://github.com/zitadel/nextgen/pull/2392) [`e9ba1b4`](https://github.com/zitadel/nextgen/commit/e9ba1b49b0e10dd83647deaa3df00446dd9bd0f9) - A successful password sign-in now replaces an outdated stored hash with one written by the project's password hashing method, so imported bcrypt or legacy hashes move to argon2id, or to the method the project chose, as users sign in. A project whose method is bcrypt keeps bcrypt. If the new hash cannot be stored, the sign-in still succeeds.

- [#2213](https://github.com/zitadel/nextgen/pull/2213) [`fae2169`](https://github.com/zitadel/nextgen/commit/fae21695f2c88de85c8b5eb0347d281a7f177895) - `GET /idps/revisions/{revision_id}` accepts a Console session cookie as the signed-in user, like the other identity provider reads, so the Console can show the document a release pins.

- [#2364](https://github.com/zitadel/nextgen/pull/2364) [`464a344`](https://github.com/zitadel/nextgen/commit/464a344d697ded78c7ac9624c85d7385be59af97) - The origins operations (`POST /projects/{id}/origins` and `POST /projects/{id}/origins/remove`) and the variable reads (`GET /variables` and `GET /variables/{name}`) accept a Console session cookie as the signed-in user, so the Console can manage a project's origins and show its variables; variable writes still take the project secret.

- [#1469](https://github.com/zitadel/nextgen/pull/1469) [`5bdb8f0`](https://github.com/zitadel/nextgen/commit/5bdb8f09e5d8828fe40d95ba1994899269d4a00c) - Set `instrumentation.trace.trust_remote_spans` (`NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS`) to `true` to continue a caller's W3C `traceparent` trace instead of starting a new one; it was accepted before but did nothing. It is off by default and trusts the caller's sampled flag over `instrumentation.trace.fraction`, so turn it on only behind a proxy or mesh you control.

### Patch Changes

- [#2336](https://github.com/zitadel/nextgen/pull/2336) [`9b5a865`](https://github.com/zitadel/nextgen/commit/9b5a8655591384c54c4335acb426958a314dc024) - The theme button on the console's Branding screen now shows which side the preview paints and opens a menu of From branding, Light and Dark, without a side the branding does not publish, instead of cycling through them behind one sun icon.

- [#2201](https://github.com/zitadel/nextgen/pull/2201) [`b4fba1a`](https://github.com/zitadel/nextgen/commit/b4fba1abc92bc49584d4308ff762a748cb197b08) - Console form field labels now use Arimo at 14px/20px with regular weight instead of the APK Futural display face.

- [#2244](https://github.com/zitadel/nextgen/pull/2244) [`cc033b4`](https://github.com/zitadel/nextgen/commit/cc033b4dcde7f207680a24483c354239088b717a) - The console's Optional marker beside form field labels now uses Arimo at 12px/16px in sentence case instead of small uppercase letters.

- [#2301](https://github.com/zitadel/nextgen/pull/2301) [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8) - The console's error screens now show the failed request's ID instead of the error code, so a support request can quote it, and `ApiError` from `@zitadel/api` carries it as `requestId`. A not-found screen names what is missing, such as "User not found", and leads back to its list; the others lead to Projects without the selected project.

- [#2361](https://github.com/zitadel/nextgen/pull/2361) [`1155fb1`](https://github.com/zitadel/nextgen/commit/1155fb1e1e8c2343aff8b2fbb69b00fa8e55ae7d) - Section headings on the console's detail screens and personal settings, such as Field definitions and Steps, now use the shared heading sizes instead of small uppercase captions.

- [#2278](https://github.com/zitadel/nextgen/pull/2278) [`c51ec40`](https://github.com/zitadel/nextgen/commit/c51ec40c6b112fa2c28b975f48bd0e0dc8734360) - The console's user detail screen shows the schema's name beside its revision box, which now holds only the revision id.

- [#2268](https://github.com/zitadel/nextgen/pull/2268) [`19c5266`](https://github.com/zitadel/nextgen/commit/19c526658a745cc11ce7f6a566a29817947042b1) - The console's Users table stays within its width however many properties a schema has: the User column and row menu stay in view while it scrolls, schema properties appear once pinned from the Columns menu, and the rest read in one Attributes column that opens them as fields, JSON or YAML. The Team column is now "Member of".

- [#2088](https://github.com/zitadel/nextgen/pull/2088) [`0cd5179`](https://github.com/zitadel/nextgen/commit/0cd5179e397767313d88484fc30eb9faf79f836f) - An authenticated request now answers `503` `unavailable` instead of `500` `internal` when the database reports a temporary failure during its credential check, so clients can retry it, and the API reference lists `unavailable` and `not_implemented` for every endpoint that checks a credential.

- [#2294](https://github.com/zitadel/nextgen/pull/2294) [`37fa78e`](https://github.com/zitadel/nextgen/commit/37fa78eb565f48ee1a12b38bf2fac0d77e4c086e) - The console's login preview works again off `localhost`, as on the hosted cloud, for a project that lists its origins: `POST /flow` now admits the origin `server.public_base` names, though a step submitted from there is still refused unless the project lists it.

- [#2297](https://github.com/zitadel/nextgen/pull/2297) [`778bdfb`](https://github.com/zitadel/nextgen/commit/778bdfb56a7e10689869c1fd7af34872446716cb) - `POST /flow/{id}/submit` now checks an opaque `Origin` (`null`), which browsers send from sandboxed frames and `data:` pages, against the project's origins, so a project that lists its origins refuses it with `req.invalid` instead of skipping the check.

- [#2269](https://github.com/zitadel/nextgen/pull/2269) [`89369c0`](https://github.com/zitadel/nextgen/commit/89369c0935f2f71a6ab3446757aa9f1ca23cafff) - Building a release that edits an existing identity provider connection, as `zitadel deploy` does after you change one, no longer fails with `500` `internal`, and switching a connection back to an earlier document reuses that revision.

- [#1410](https://github.com/zitadel/nextgen/pull/1410) [`30a113d`](https://github.com/zitadel/nextgen/commit/30a113d205c5ab64a5784bd55e7ed94a123e81a1) - A server that fails to start now logs why at `ERROR`, in the configured log format, so the reason also shows with `instrumentation.log.level: warn`, where it used to be logged at `INFO` or, at that level, not at all.

- [#2205](https://github.com/zitadel/nextgen/pull/2205) [`66ea694`](https://github.com/zitadel/nextgen/commit/66ea694fb7bd4a3b979260efc7a85649764d6772) - A caller whose grants in a project are scoped to a team or a single resource now gets `404`, as for an id that names nothing, instead of `403` when reading or updating a resource outside every scope it holds, so it no longer learns whether that resource exists.

- [#2228](https://github.com/zitadel/nextgen/pull/2228) [`8e962e8`](https://github.com/zitadel/nextgen/commit/8e962e854d1e2840dbd71d420103294c1d61cbb7) - Reading an identity provider connection, its revisions or a schema by id now answers not found when the request's `project_id` names a project the resource is not in, where a project secret used to get it from its own project.

- [#2352](https://github.com/zitadel/nextgen/pull/2352) [`219a504`](https://github.com/zitadel/nextgen/commit/219a5042f2048a11939f8d7f1271b8efd21db107) - Removing a stream from `instrumentation.log.streams` now drops that stream's log lines. Before, every stream was logged whatever the list said. `instrumentation.log.add_source` now applies to the lines written through the zlog helpers as well; before, those lines never carried a source.

- [#2345](https://github.com/zitadel/nextgen/pull/2345) [`f85c3e7`](https://github.com/zitadel/nextgen/commit/f85c3e71fe6811e8f4cbd085838fa1d6fa5ba8b5) - Server error logs no longer include a stack trace by default. Set `instrumentation.log.errors.stack_trace: true` or `NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE=true` to turn it back on while debugging.

- [#2246](https://github.com/zitadel/nextgen/pull/2246) [`ae9d6ab`](https://github.com/zitadel/nextgen/commit/ae9d6ab58abe244ce5dc80a403a440b360739652) - A change a console session makes in another project is now recorded in that project's events, not in the events of the project the session belongs to.

## 0.1.0

### Minor Changes

- [#2142](https://github.com/zitadel/nextgen/pull/2142) [`f4115f8`](https://github.com/zitadel/nextgen/commit/f4115f84a8c749d40c1d27c5698ef5c2ea88d723) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The console's user detail screen now edits a boolean attribute with a switch and saves it as `true` or `false`. Optional fields are marked "Optional" beside their label. A cleared required field now says "This field is required." next to it, and a partly cleared date keeps Save off instead of deleting the stored date. An unsaved edit now survives a switch to the Authentication tab and back. The fields are locked while a save runs, so nothing typed meanwhile is lost.

- [#2135](https://github.com/zitadel/nextgen/pull/2135) [`7066bf8`](https://github.com/zitadel/nextgen/commit/7066bf86ad807ab8278e6c588f40e13f5e3be683) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The console's user detail screen now shows which schema revision a user is on, and links to that schema.

- [#1884](https://github.com/zitadel/nextgen/pull/1884) [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b) Thanks [@vitorbari](https://github.com/vitorbari)! - `GET /deployments/{deployment_id}` reads one deployment and `GET /deployments` lists them newest first, each with its `kind` and `status`. `origin` narrows the list to one origin, `live=true` lists what is served now, and `expand=release` embeds the release each deployment made live.

- [#1736](https://github.com/zitadel/nextgen/pull/1736) [`77a4f86`](https://github.com/zitadel/nextgen/commit/77a4f8630ddec71c66cb442d64b982ba6e14bb38) Thanks [@vitorbari](https://github.com/vitorbari)! - Every deployment carries a `kind`, `primary` or `preview`, and a `status`, `live` or `inactive`. Primary origins are deployed as a whole with `targets: ["primary"]`, so they all serve the same deployment, and a rollback re-deploys to every primary origin the project has.
  
  **Breaking:** a deploy that names a primary origin answers `400` with `dep.invalid`; deploy to `primary` instead.

- [#1883](https://github.com/zitadel/nextgen/pull/1883) [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be deployed to a project's primary origins with `POST /deployments` and `targets: ["primary"]`, which covers every primary origin. Deploying the release that is already live answers `200` and writes nothing, and `expected_deployment_id` guards against racing another deploy with `409` `dep.conflict`.

- [#1886](https://github.com/zitadel/nextgen/pull/1886) [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557) Thanks [@peintnermax](https://github.com/peintnermax)! - `GET /users/{user_id}/password` reports when the user's current password was set (`set_at`), and leaves it out when the user has none. It never returns the password or its hash. It takes `user.read`, or a Console session with access to the user's project, and the generated client gains `getUserPasswordState`.

- [#2107](https://github.com/zitadel/nextgen/pull/2107) [`f80ea64`](https://github.com/zitadel/nextgen/commit/f80ea64893ce78a1a5511f1baef214d9b9869217) Thanks [@livio-a](https://github.com/livio-a)! - A password longer than 64 characters is now rejected with the error code `user.password_policy_violation` instead of `user.password_too_long` when it is set through the API (`PUT /users/{user_id}/password`); the response's `details.details` holds `{"violations": {"max_length": 64}}`. During sign-up, with a password or through a social provider, the same rejection now appears as an error on the sign-up step instead of the request failing; in the default sign-up flow that is the step with the password field, so the user can choose another password. Clients that match on `user.password_too_long` for over-long passwords should also handle `user.password_policy_violation`; `user.password_too_long` remains for passwords the project's hashing method cannot take.

- [#2043](https://github.com/zitadel/nextgen/pull/2043) [`0e1ee74`](https://github.com/zitadel/nextgen/commit/0e1ee74cd4aa9239d90c91831fa0f4028003e7c6) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Runtime operations document how a request finds its release from the browser `Origin` header. `POST /flow` takes `Origin` as the input that selects the deployment; an origin that matches no project pattern answers `403` with `proj.origin_not_allowed`, a preview URL with no live preview answers `403` with `proj.preview_not_live`, nothing deployed answers `409` with `rel.not_deployed`, and a revoked release answers `409` with `rel.revoked`. Later flow steps and app-plane auth-attempt operations re-use the sealed deployment and only refuse with `rel.revoked` (plus `proj.mismatch` / `rel.not_deployed` on create and handoff exchange). The server still serves today's behavior until the resolution path lands.

- [`5dea188`](https://github.com/zitadel/nextgen/commit/5dea1885224ee60b41c268ed501e179e0c648c6a) Thanks [@adlerhurst](https://github.com/adlerhurst)! - `POST /flow` resolves the release from the browser `Origin` header: the gate admits the origin against the project's patterns and live previews, the newest deployment to that exact origin is the target, and that deployment's release is sealed into `_zflow` as `deployment_id` and `release_id`. An origin that matches no pattern answers `403` with `proj.origin_not_allowed`, a preview URL with no live preview answers `403` with `proj.preview_not_live`, nothing deployed to a pattern-matched origin answers `409` with `rel.not_deployed`, and a revoked release answers `409` with `rel.revoked`. A request with no `Origin`, or an open admission (empty allowlist / loopback) with nothing deployed yet, keeps the previous newest-revision path until the project default target lands.

- [#2160](https://github.com/zitadel/nextgen/pull/2160) [`4d661a6`](https://github.com/zitadel/nextgen/commit/4d661a6fd1f392a496424803c320741f8755b628) Thanks [@fforootd](https://github.com/fforootd)! - The "You already have an account" step after a sign-in with an identity provider now carries the account's email when the provider verified it (as `step.identifier`, so a password manager offers the matching password), no longer offers the provider that just led there, and offers "Use a passkey" only to an account that has one.

- [#1894](https://github.com/zitadel/nextgen/pull/1894) [`aae6e07`](https://github.com/zitadel/nextgen/commit/aae6e07dddd858ee21b09a5ce4bf68d269b2bca6) Thanks [@wim07101993](https://github.com/wim07101993)! - User attribute errors now name the fields to fix. When `POST /users`, `PATCH /users/{user_id}` or `PATCH /users/me` refuses attributes that fail the user schema, the answer is `400 req.invalid`, the same as for a malformed body, and `details.details.fields` lists every failing field by its path from the request body, such as `attributes.country` or `attributes.address.zip`. A unique value another user holds still answers `409 user.already_exists`, and `details.details.fields` now names the attributes whose value is taken in the same form, without naming the user who holds it. Clients that matched `user.invalid` for schema failures should match `req.invalid`.

- [#2202](https://github.com/zitadel/nextgen/pull/2202) [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030) Thanks [@peintnermax](https://github.com/peintnermax)! - Add `GET /users/me/passkeys`, `GET /users/me/identity_links` and `GET /users/me/password`: the signed-in user's own passkeys, linked identity provider accounts and password state, readable with the session alone. Like the other `/users/me` reads they take an optional `project_id`, and refuse a session of another project with `403 sess.project_mismatch`. The `@zitadel/api` client gains `listMyPasskeys()`, `listMyIdentityLinks()` and `getMyPasswordState()`.

### Patch Changes

- [#2211](https://github.com/zitadel/nextgen/pull/2211) [`d66f2ee`](https://github.com/zitadel/nextgen/commit/d66f2eecf3ed3814a277c86ae5837fd04c3fef1b) Thanks [@fforootd](https://github.com/fforootd)! - Fix an authentication bypass: a sign-in through `POST /auth_attempts` could
  issue a session after verifying only the user's identifier, with no password,
  passkey, or SSO. An attempt created without required checks counted as complete
  as soon as the identifier resolved, and the project's publishable key, which is
  public by design, can call these endpoints, so anyone holding it could sign in
  as any user whose identifier they knew.
  
  An attempt now completes only once it carries a verified password, passkey, or
  SSO factor, and `POST /auth_attempts/{id}/handoff` refuses one without it with
  `att.not_completed`. A client that drives the auth-attempt API directly must
  verify one of those factors before it asks for a handoff. Sessions issued
  through this gap before you upgrade stay valid until they expire: list your
  active sessions and revoke any whose only factor is `identifier`.

- [#1885](https://github.com/zitadel/nextgen/pull/1885) [`b69348e`](https://github.com/zitadel/nextgen/commit/b69348e0741c91073a876daefeb39408d0e2faf6) Thanks [@peintnermax](https://github.com/peintnermax)! - The console's user detail screen follows the updated design. Overview heads the
  profile with the user's schema and saves edited attributes with a Save button;
  only the changed attributes are sent, and a cleared optional field is removed.
  The Authentication tab lists the passkey state as a label and its value, with
  when the passkey was verified, and the identity providers in the same style.

- [#2192](https://github.com/zitadel/nextgen/pull/2192) [`54000c1`](https://github.com/zitadel/nextgen/commit/54000c1c17aceb0553c462b2195ed32f39b30a30) Thanks [@peintnermax](https://github.com/peintnermax)! - The console's users list keeps its attribute columns in the same order on every load; before, a list mixing user schemas could reshuffle them depending on which schema loaded first. Each row's ID gains a copy button, shown on hover or focus, which copies the whole ID even where the column truncates it.

- [#2188](https://github.com/zitadel/nextgen/pull/2188) [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b) Thanks [@fforootd](https://github.com/fforootd)! - Declare the error codes that the branding, event, team, project-claim and health operations return. Their error response described only the generic `{ code, message }` shape, so the OpenAPI document and the API reference did not list which codes these 17 operations can send. Each now names its codes, like every other operation, and the `@zitadel/api` client gains a code-discriminated `<Operation>Default` type for each (for example `GetTeamDefault`) to branch on.

- [#2166](https://github.com/zitadel/nextgen/pull/2166) [`fe8b825`](https://github.com/zitadel/nextgen/commit/fe8b82561af2d28a31ddea18b0ae972c8e7a92a1) Thanks [@fforootd](https://github.com/fforootd)! - Step-up sign-in now requires proof that the caller holds the session. `POST /auth_attempts` and `POST /flow` take a new `session_token` field. A request that names an existing `session_id` must also send that session's `session_token`, as `POST /sessions` or `POST /sessions/exchange` returned it. A request that sends only `session_token` runs against the token's session. Before this, a `session_id` alone was accepted. The new attempt then inherited that session's verified factors, so a caller who knew a session id but did not hold the session could complete a step-up on it and receive a fresh session token. A `session_id` without a matching `session_token` of the same project is now refused with `400` (`att.invalid_request` on attempts, `req.invalid` on flows).

## 1.0.0-alpha.28

### Minor Changes

- [#1802](https://github.com/zitadel/nextgen/pull/1802) [`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab) Thanks [@peintnermax](https://github.com/peintnermax)! - Add `GET /users/me/schema` and `GET /users/me/teams`: the signed-in user's own schema and team roster, readable with the session alone. Every `/users/me` endpoint now answers a refused session with `401 auth.unauthorized`. The `@zitadel/api` client gains `getMyUserSchema()` and `listMyTeams()`.

- [#1858](https://github.com/zitadel/nextgen/pull/1858) [`83ffa22`](https://github.com/zitadel/nextgen/commit/83ffa22d6d8945e8234ced513083b3f17d85a5f0) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Build a release from a `.zitadel/` configuration bundle in one request (`POST /releases/build`): every resource failure is reported at once under `400 rel.invalid`, matching content reuses any prior revision (so rebuilding older content returns the existing release without allocating), and a missing handle answers `rel.unresolved_reference`.

- [#1890](https://github.com/zitadel/nextgen/pull/1890) [`aa3454d`](https://github.com/zitadel/nextgen/commit/aa3454dba80ba69124053a975e3d53c7b6a99a2e) Thanks [@peintnermax](https://github.com/peintnermax)! - A platform user can rename the personal team created for them at sign-up: it is created with an `editor` grant scoped to that team.

- [#1801](https://github.com/zitadel/nextgen/pull/1801) [`7c7bd5d`](https://github.com/zitadel/nextgen/commit/7c7bd5d731c90e3624b2b8fbfe62f6f719492adc) Thanks [@peintnermax](https://github.com/peintnermax)! - Seed the platform project with a user schema that adds an optional `name`, designated as `x-display`, so the people operating Zitadel — the cloud's admin and the local `zitadel start` admin — can name themselves. Customer projects keep the default schema unchanged, and registration still asks for an email only. A platform project that already exists keeps its schema until it is reseeded.

- [#2080](https://github.com/zitadel/nextgen/pull/2080) [`628e101`](https://github.com/zitadel/nextgen/commit/628e101e5c254ab8bdaca830fc6e4acbd084b41e) Thanks [@fforootd](https://github.com/fforootd)! - `DELETE /sessions/me` and `GET /sessions/me/csrf` take the same optional
  `project_id` as `GET /sessions/me`, and answer a session of another project
  with `403 sess.project_mismatch`. A refused sign-out leaves that session signed
  in and keeps its cookie. `<zitadel-session>`, `<zitadel-logout>` and the console
  send their project when they sign out, and the console also when it reads its
  CSRF token. Signing out with `<zitadel-session>` or `<zitadel-logout>` after the
  session already ended, in another tab or by expiring, now completes instead of
  showing an error.

  In `@zitadel/api`, `revokeMySession()` and `getMySessionCsrfToken()` now take
  their query parameters first: call `revokeMySession(undefined, init)` and
  `getMySessionCsrfToken(undefined, init)` where you passed `init` alone.

- [#2140](https://github.com/zitadel/nextgen/pull/2140) [`767f391`](https://github.com/zitadel/nextgen/commit/767f391de04c1209c7b3d114c8b3ff87bda13667) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `PATCH /users/{user_id}` now accepts the Console session cookie as the signed-in user, like reading and deleting a user.

- [#1888](https://github.com/zitadel/nextgen/pull/1888) [`43b52f6`](https://github.com/zitadel/nextgen/commit/43b52f627ce1fb09765f5726102342fb031c5a5e) Thanks [@peintnermax](https://github.com/peintnermax)! - `GET /users/{id}/teams` accepts the Console session cookie, gated like the membership expansion on `POST /users/query`.

- [#2076](https://github.com/zitadel/nextgen/pull/2076) [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f) Thanks [@fforootd](https://github.com/fforootd)! - The server SDKs now count a session as signed in only when it belongs to the
  app's own project. A session of another project on the same server, such as a
  second app on the same host or the console of a local `zitadel start`, reads
  as signed out in `protectedRoutes`, `auth()` and `getAuth()`, and its cookie is
  left in place for the app it belongs to.

  The project comes from the new `projectId` middleware option, else
  `ZITADEL_PROJECT_ID`, else the framework's public project id variable
  (`NEXT_PUBLIC_`, `VITE_` or `PUBLIC_ZITADEL_PROJECT_ID`). `zitadel setup`
  already writes these to `.env.local`. A deployment that sets none of them must
  set `ZITADEL_PROJECT_ID`, or nobody is signed in. With `@zitadel/sdk-nuxt`, the
  public project id (`NUXT_PUBLIC_ZITADEL_PROJECT_ID`) decides unless
  `nextgen.projectId` names one, so a built server follows it at runtime. A JWT
  session token must name the project in its `aud` claim. `auth()` in
  `@zitadel/sdk-next` also takes the project of `configureZitadel()`; with
  `createProxy(config)`, pass the same project to `auth()` when it lives only in
  that handle.

  `GET /sessions/me` takes an optional `project_id` and answers a session of
  another project with `403 sess.project_mismatch`. The SDKs send it, and so do
  `getSession()` in `@zitadel/sdk-next`, `<zitadel-session>`, `<zitadel-logout>`
  and the console. `getSession()` takes the project from its `projectId` option,
  `configureZitadel()` or `NEXT_PUBLIC_ZITADEL_PROJECT_ID`, and without one reads
  as signed out. Signing out with `<zitadel-logout>` or `<zitadel-session>` no
  longer ends another project's session. The `AGENTS.md` guidance that
  `zitadel setup` writes now tells agents to read the session this way.

  A Bearer token that is not this app's no longer decides what happens to the
  session cookie that came with it: the cookie is judged, and cleared only when
  the backend refuses it, on its own.

  In `@zitadel/api`, `getMySession()` now takes its query parameters first: call
  `getMySession(undefined, init)` where you called `getMySession(init)`. In
  `@zitadel/sdk-core`, `checkOpaqueSessionToken()` and
  `validateOpaqueSessionToken()` take the project id as a fourth argument, and
  `resolveSession()` is the one implementation of these rules behind every server
  SDK's middleware.

  The `@zitadel/sdk-next` middleware also no longer lets a session that has not
  finished signing in through `protectedRoutes`.

- [#2110](https://github.com/zitadel/nextgen/pull/2110) [`5bf2573`](https://github.com/zitadel/nextgen/commit/5bf257321b290dc54befe3a32b4c39027bd25a2b) Thanks [@livio-a](https://github.com/livio-a)! - Signing out with the session cookie (`DELETE /sessions/me`) now needs the
  session's CSRF token in `X-Zitadel-CSRF`, like every other write the cookie
  authenticates; without it the server answers `403 auth.csrf_invalid` and the
  session stays signed in. `<zitadel-session>` and `<zitadel-logout>` read the
  token from `GET /sessions/me/csrf` and send it.

  **Breaking:** an app on an older `@zitadel/components` cannot sign out against
  this server. Update `@zitadel/components` (or the SDK that bundles it) together
  with the server. Code that calls `revokeMySession()` itself must first read the
  token with `getMySessionCsrfToken()` and send it in the `X-Zitadel-CSRF` header,
  or set it once with `setApiCsrfToken()`.

- [#2098](https://github.com/zitadel/nextgen/pull/2098) [`f65cebe`](https://github.com/zitadel/nextgen/commit/f65cebe8142daaab33882a8ae22822a75bd94e6f) Thanks [@fforootd](https://github.com/fforootd)! - `GET /users/me`, `PATCH /users/me` and `GET /users/me/projects` take the same
  optional `project_id` as `GET /sessions/me`, and answer a session of another
  project with `403 sess.project_mismatch` without reading or changing the user.
  The console sends its project on these calls: when the cookie holds an app's
  session instead, as on `localhost` after an app on another port signs in, the
  console asks you to sign in again rather than showing that app's user or
  projects.

  In `@zitadel/api`, `getMyUser()` and `patchMyUser()` now take their query
  parameters before the request options: call `getMyUser(undefined, init)` and
  `patchMyUser(body, undefined, init)` where you passed `init` directly.

- [#2134](https://github.com/zitadel/nextgen/pull/2134) [`e90dade`](https://github.com/zitadel/nextgen/commit/e90dade940d52ce4827ed63d0171d0de68cf2959) Thanks [@fforootd](https://github.com/fforootd)! - `GET /users/me/schema` and `GET /users/me/teams` take the same optional
  `project_id` as `GET /users/me`, and answer a session of another project with
  `403 sess.project_mismatch` without reading that user's schema or teams.

  In `@zitadel/api`, `getMyUserSchema()` now takes its query parameters before the
  request options: call `getMyUserSchema(undefined, init)` where you passed `init`
  directly.

### Patch Changes

- [#2056](https://github.com/zitadel/nextgen/pull/2056) [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf) Thanks [@fforootd](https://github.com/fforootd)! - Built-in schemas are now named under `https://zitadel.com/schemas/v1`, for example `https://zitadel.com/schemas/v1/user-schema.json`, instead of `https://nextgen.com/api/schemas`, a domain Zitadel does not own. The base is an identifier, not an address: the server never fetches a URL in either namespace. Existing projects need no change: a built-in schema's id resolves under either base everywhere the API reads one, including `GET /schemas/{id}`, a flow definition's `user_schema`, a release's schema pointer, the users list's `schema` filter, and bootstrap user documents. A server still configured with the previous base accepts the new ids too. Projects created by `zitadel setup` from now on reference the new URLs, so pair this CLI with a server from this release or later.

- [#2137](https://github.com/zitadel/nextgen/pull/2137) [`2981820`](https://github.com/zitadel/nextgen/commit/2981820879b27d300c0c39b792c891df1ff9f341) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Reloading or opening a console or login UI link whose last path segment holds a dot, such as a schema whose id is its `$id` URL, now loads the page instead of answering 404, and so does any other missing path under the console or login UI. Missing files under `assets/` still answer 404.

- [#2152](https://github.com/zitadel/nextgen/pull/2152) [`61fad70`](https://github.com/zitadel/nextgen/commit/61fad700031c3d7331a1f0bd0dcda188e513254d) Thanks [@fforootd](https://github.com/fforootd)! - The console now opens on Users instead of an empty Teams page, after
  `zitadel console`, sign-in and "Open the console" after a claim, so the people
  who signed up through your app are the first thing you see. The Users table
  shows each value once: a user's email no longer repeats across the User,
  Identifier and Email columns under the default user schema, the identifier sits
  under a display name when the schema has one, and the table fits a 1024px
  window without scrolling sideways (a long user ID is shortened, with the full
  ID in its tooltip).

- [#1853](https://github.com/zitadel/nextgen/pull/1853) [`bd5b5f6`](https://github.com/zitadel/nextgen/commit/bd5b5f67c5adf50067716c012183efa73b175cc3) Thanks [@peintnermax](https://github.com/peintnermax)! - Login and registration fields now measure `minLength` and `maxLength` in characters, as the user schema does, rather than in bytes. A value with accented letters or emoji could previously pass a minimum length while being too short, and a name at its maximum length was rejected before reaching it.

- [#2150](https://github.com/zitadel/nextgen/pull/2150) [`437c7f1`](https://github.com/zitadel/nextgen/commit/437c7f127395ac45c8b014948c627516c1f9b4af) Thanks [@fforootd](https://github.com/fforootd)! - `<zitadel-login>` and `<zitadel-session>` no longer load Arimo from Google Fonts
  by default, so an unbranded sign-in page sends no visitor data to a font CDN.
  Without a branding `typography.font_url` the login renders in Arimo where the
  browser already has it and in the system font otherwise; set `font_url` (on a
  `variant="page"` login) or load a face in your app to choose one. The server's
  hosted login page now serves Arimo from its own origin.

- [#2036](https://github.com/zitadel/nextgen/pull/2036) [`f2b8ff4`](https://github.com/zitadel/nextgen/commit/f2b8ff40807523e42cc0fc8318f4aceb11e4021e) Thanks [@wim07101993](https://github.com/wim07101993)! - `PATCH /users/{user_id}` now moves a user only to another revision of its own schema, one with the same `objectType`, older or newer. A `schema` with a different `objectType` is rejected with `user.invalid`, and `details` names the user's current schema and the requested one with their `objectType`s. Before, any registered schema was accepted. Moving back to an older revision is validated like moving forward: send the attribute changes it needs, such as `null` for an attribute it does not declare. Values removed by an earlier move are not restored.

## 1.0.0-alpha.27

### Patch Changes

- [#2059](https://github.com/zitadel/nextgen/pull/2059) [`0f7a1e4`](https://github.com/zitadel/nextgen/commit/0f7a1e473c4c93b8da95c5b0cff6bbde07dc0701) Thanks [@fforootd](https://github.com/fforootd)! - The console's sign-in page is stricter about where it sends you after sign-in. A `?next=` that holds a backslash or a control character, or whose `.` and `..` segments leave a path starting with `//`, such as `/\evil.example`, `/%09/evil.example` or `/.//evil.example`, is ignored, and you land on the console's start page. A `next` with `..` segments now stays inside the console instead of climbing out of its path. A deployed console never sent anyone to another site this way: its path prefix, `/ui/console` or `/console` in the hosted cloud, kept these targets on its own origin.

- [#2057](https://github.com/zitadel/nextgen/pull/2057) [`bde5023`](https://github.com/zitadel/nextgen/commit/bde50236d51917b07070fbc443127fed52597ae5) Thanks [@fforootd](https://github.com/fforootd)! - Creating a schema now always fails with `sch.fetch_timeout` when fetching it
  and its `$ref` chain takes longer than `schema.resolve_timeout`. Previously a
  fetch that finished just after the limit could still be accepted.

- [#2060](https://github.com/zitadel/nextgen/pull/2060) [`2d4f5f0`](https://github.com/zitadel/nextgen/commit/2d4f5f06d635d8451f5e7d1b68312c7370be18c4) Thanks [@fforootd](https://github.com/fforootd)! - Signed-in sessions now last 24 hours by default. Until now a session expired
  10 minutes after sign-in, so users were signed out every 10 minutes, even while
  they were using the app. The 24 hours run from sign-in; using the session does
  not extend them. Anonymous sessions created before sign-in still last 10
  minutes. To choose another lifetime, set `session.default_ttl`
  (`NEXTGEN_SESSION_DEFAULT_TTL`), up to `session.max_ttl` (30 days unless set);
  `10m` keeps the old behavior.

## 1.0.0-alpha.26

### Minor Changes

- [#1811](https://github.com/zitadel/nextgen/pull/1811) [`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd) Thanks [@peintnermax](https://github.com/peintnermax)! - Add `GET /users/{user_id}/identity_links`, which lists the identity provider
  accounts linked to a user, oldest first and cursor-paged. Each entry carries
  the link's id, the connection id (`GET /idps/{id}` resolves it) and when the
  account was linked; the provider's subject and claims are never returned. It
  takes `user.read` or the console session. The generated `@zitadel/api` client
  gains `listUserIdentityLinks`.

- [#1634](https://github.com/zitadel/nextgen/pull/1634) [`980b3d0`](https://github.com/zitadel/nextgen/commit/980b3d073d661d89c8fe1749bd6cf5f28e29e589) Thanks [@peintnermax](https://github.com/peintnermax)! - The console has an Authentication screen, between Users and Login flows in the project sidebar. Its Sign-in methods tab lists every method in use, Passkey, Password and each identity provider, with the user schemas that allow it and when they last changed. Its Identity providers tab lists the project's connections, newest first, with the schemas that use each one, and opens a read-only detail page with the slug, client ID, the schemas and login flows that reference the connection, and the stored document. The user schema screens also show the provider slugs a schema lists.

- [#1679](https://github.com/zitadel/nextgen/pull/1679) [`4239401`](https://github.com/zitadel/nextgen/commit/42394013668e08343570e46017e51845c30f84da) Thanks [@vitorbari](https://github.com/vitorbari)! - The database can now store deployments to origins, previews, and revoked
  releases. Nothing uses this yet: the deployment, preview and revoke endpoints
  still answer 501.

  - **Deployments go to origins.** A deployment records one release and the
    origins it went to, such as `https://app.acme.com`. An origin serves the
    latest deployment made to it. Deployments are never changed after they are
    written, so every origin keeps its full history.
  - **Two deploys at once to the same origin can't both win.** The second one is
    refused and has to try again.
  - **Previews.** A deployment to a preview URL also stores when that preview
    expires. Expired previews stop serving and can be removed, without losing
    their history.
  - **Revoked releases.** A release can be marked as revoked.
  - **Environments are gone from deployments.**

- [#1641](https://github.com/zitadel/nextgen/pull/1641) [`0a47892`](https://github.com/zitadel/nextgen/commit/0a478925616d82135943c81c21e593d6503e7d2d) Thanks [@vitorbari](https://github.com/vitorbari)! - A deployment can target preview URLs. Deploying to URLs that match the project's preview patterns creates or renews a preview for each, with its expiry set from `ttl`, and each target carries that expiry as `expires_at`. `GET /projects/{project_id}/previews` lists the live previews and `POST /projects/{project_id}/previews/remove` ends one by URL, answering `204` whether or not a preview was live. A preview deployment freezes the preview variable values, with no fallback to the primary ones. The preview operations answer `501` until the server deploys to targets.

- [#1642](https://github.com/zitadel/nextgen/pull/1642) [`8fb871a`](https://github.com/zitadel/nextgen/commit/8fb871ad9c53282e4167e7f3ced1bbef023cb0f4) Thanks [@vitorbari](https://github.com/vitorbari)! - `POST /deployments/{deployment_id}/rollback` re-deploys an earlier deployment: a new deployment with the same release and targets, `reason: rollback`, and `rollback_to` naming the one it re-applied. It re-applies the variable values that deployment resolved. A deployment to preview URLs answers `400` with `dep.invalid`, and one with a target that is no longer a primary origin answers `403` with `proj.origin_not_allowed`. The operation answers `501` until the server deploys to targets.

- [#1640](https://github.com/zitadel/nextgen/pull/1640) [`79164ad`](https://github.com/zitadel/nextgen/commit/79164ad5deac32bf30eb5848205f98c2d29eacb5) Thanks [@vitorbari](https://github.com/vitorbari)! - Deployments target origins instead of environments. `POST /deployments` names the release by `release_id` or `content_hash` and takes `targets`: `primary` for every primary origin of the project, or exact origins. It answers the deployment, and a stale `expected_deployment_id` answers `409` with `dep.conflict` carrying the actual newest deployment. A deployment carries its resolved `targets` and `rollback_to` in its metadata; `promote` and the source environment fields are gone. `GET /deployments` filters by `origin` and takes `live=true` for what each target serves now. A release referencing a variable with no value answers `400` with `dep.variables_missing`, naming the missing variables; a changed variable value makes the same release a new deployment. The deployment operations answer `501` until the server deploys to targets.

- [#1682](https://github.com/zitadel/nextgen/pull/1682) [`fdd28f6`](https://github.com/zitadel/nextgen/commit/fdd28f6b189624d5f6dca04ed20caf4b068343ed) Thanks [@vitorbari](https://github.com/vitorbari)! - The API contract names a flow definition's `user_schema` by the schema's `objectType`, resolved to the project's newest revision of that schema. A schema id is still accepted on write and is stored as its `objectType`. The server does not store the `objectType` yet.

- [#1683](https://github.com/zitadel/nextgen/pull/1683) [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553) Thanks [@vitorbari](https://github.com/vitorbari)! - A flow definition names its user schema by `objectType` and runs against the project's newest revision of it. `POST /flow_definitions` still accepts a schema id and stores the `objectType` it names, so reading a definition back returns the `objectType`.

  The default login flows name `human-user`, and `getDefaultLoginFlow` no longer takes `userSchemaUrl`. `zitadel sso enable` finds a flow that names its schema by `objectType`, and the console links a flow to the revision it runs against.

- [#1633](https://github.com/zitadel/nextgen/pull/1633) [`290dfe6`](https://github.com/zitadel/nextgen/commit/290dfe6f1c9b45d592e42703573a6acd5b16fa2a) Thanks [@wim07101993](https://github.com/wim07101993)! - Each sign-in provider connection now has its own callback route, `GET /__nextgen/idp/{slug}/callback`, also served as `/idp/{slug}/callback` for a scaffolded app's SDK proxy. The authorize request and the token exchange send it as `redirect_uri`. The shared `/__nextgen/idp/callback` route is removed. This is a breaking change: if you registered it at a provider, register the connection's own URI instead, for example `http://localhost:3000/__nextgen/idp/google/callback`, or sign-in with that provider fails. `zitadel sso enable --provider <slug>` prints it. The route defends against the IdP mix-up attack (RFC 9700 §4.4): a callback whose path names another connection than the one the sign-in started with is refused before any code exchange, the step the sign-in started from shows `error.sso_failed`, and the events stream records `auth.sso.exchange.failed`, or `auth.sso.authorization.failed` when no code arrived. When the provider sends the RFC 9207 `iss` parameter, the callback also refuses a value that is not the connection's issuer, the same way. A response without `iss` is not refused, even from a provider that advertises it. The SDK `proxyPath` docs name the new route.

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

- [#1630](https://github.com/zitadel/nextgen/pull/1630) [`3949dab`](https://github.com/zitadel/nextgen/commit/3949daba71747aa6590ef6d454df482329f3322b) Thanks [@peintnermax](https://github.com/peintnermax)! - feat: password fields in `<zitadel-login>` now have a show/hide button, as
  NIST SP 800-63B recommends. It is on by default; set `suppress-password-toggle`
  on the element (a `suppressPasswordToggle` prop on every framework wrapper) to
  hide it. The setting belongs to the embedding page and is not stored with the
  branding.

  The button replaces the clear button on password fields, so the field shows
  one icon. It sits in the tab order right after the input, so keyboard users
  can reach it, while a pointer click keeps focus in the field. A revealed
  field opts out of spellcheck and autocorrect, and it is hidden again on
  submit, form reset and step change. The widget applies the setting to its
  fields directly, so it also holds for ejected templates; it is not a
  `<zl-field>` attribute.

  `@zitadel/testing`: the flow helpers' label fallback (`flowField` with a
  `label`, used by `loginWithPassword` and `registerWithPassword`) now matches
  the field by its textbox role, so the toggle's "Show password" name never
  competes with the password field.

- [#1677](https://github.com/zitadel/nextgen/pull/1677) [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Project create/get/query now return typed `origins` (`pattern` + `kind`) instead of `preview_origins`. Nested `POST /projects/{id}/origins` and `.../origins/remove` are available (server returns 501 until the origins service ships).

- [#1678](https://github.com/zitadel/nextgen/pull/1678) [`609be5d`](https://github.com/zitadel/nextgen/commit/609be5dea570fcfc25e4b290895204866e3a0360) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Project origins are stored and validated on create and add: nested add/remove endpoints no longer return 501, shared-host wildcards without a tenant label are rejected, and `origins.shared_hosts` replaces the default host→allow-regexp map when set.

- [#1784](https://github.com/zitadel/nextgen/pull/1784) [`35effc4`](https://github.com/zitadel/nextgen/commit/35effc49f32dcdf735edd184f7742c692626794b) Thanks [@vitorbari](https://github.com/vitorbari)! - `POST /releases` checks that a release is complete and consistent: every schema and identity provider its flows and schemas name must be in the release, and every flow must be valid against the user schema it is released with. Releases can now include identity provider connections.

- [#1618](https://github.com/zitadel/nextgen/pull/1618) [`81a9a44`](https://github.com/zitadel/nextgen/commit/81a9a4491949456845575708b65c6dafff4f863d) Thanks [@vitorbari](https://github.com/vitorbari)! - The API contract gains `POST /releases/build`, which builds a release from the resources as authored on disk, allocating revisions where the content changed. `POST /releases` keeps pinning existing revisions. Releases can now pin IDP connections: `idp` is a pointer kind, handled by the connection's `slug`, and the bundle carries `idps`. The server does not build releases yet and answers `POST /releases/build` with `501`.

- [#1620](https://github.com/zitadel/nextgen/pull/1620) [`af30e44`](https://github.com/zitadel/nextgen/commit/af30e44b2d4414725ab43c12798689d6dee1a2a0) Thanks [@vitorbari](https://github.com/vitorbari)! - Every release carries `content_hash`, a `sha256:`-prefixed digest of the content it pins, which a client can compute from `.zitadel/` before sending it. `GET /releases` takes a `content_hash` filter that answers the one release with that digest or an empty list.

- [#1619](https://github.com/zitadel/nextgen/pull/1619) [`14e0195`](https://github.com/zitadel/nextgen/commit/14e01952d5a4fd02af90778bf2adfa422f954bad) Thanks [@vitorbari](https://github.com/vitorbari)! - A release can be revoked. `POST /releases/{release_id}/revoke` sets `revoked_at`, carried on every release representation, and emits `release.revoked`. A revoked release cannot be deployed and is refused wherever it would be served. A release that any origin still serves cannot be revoked; the call answers `409` with `rel.in_use`.

- [#1643](https://github.com/zitadel/nextgen/pull/1643) [`3dfdfeb`](https://github.com/zitadel/nextgen/commit/3dfdfebba5d0ba022a3b4c5621f3a02a9ff8b9ba) Thanks [@vitorbari](https://github.com/vitorbari)! - Environments are gone. `GET /environments`, `GET /environments/{name}` and the `environment.created` event are removed, the CLI drops `zitadel environments list` and `zitadel environments get`, and projects are created without the default `dev`, `staging` and `prod` environments. Variables belong to the project alone: `environment_name` on the variable operations answers `env.not_found`. The deployment operations answer 501 until deployments target origins.

- [#1734](https://github.com/zitadel/nextgen/pull/1734) [`70dae57`](https://github.com/zitadel/nextgen/commit/70dae57fd8b4256a6be18f69deb633676f25b923) Thanks [@vitorbari](https://github.com/vitorbari)! - A user schema must declare `objectType`. `POST /schemas` refuses one without it, and the shipped user-schema meta-schema requires it.

- [#1638](https://github.com/zitadel/nextgen/pull/1638) [`2b64f55`](https://github.com/zitadel/nextgen/commit/2b64f552496bee0872acb1990176f981ca4a6e46) Thanks [@peintnermax](https://github.com/peintnermax)! - `POST /idps/query` and `GET /idps/{id}` accept a Console session cookie as the signed-in user, so the Console can read a project's identity provider connections without a project secret. Creating and revising connections still needs the secret.

- [#1514](https://github.com/zitadel/nextgen/pull/1514) [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9) Thanks [@grvijayan](https://github.com/grvijayan)! - A step with `on_success: create_user_with_sso` now creates the user from a sign-in provider's identity. When `sso_user_not_found` routes an unlinked identity to this step, the step is prefilled with the provider's claims. Its submit creates the user from the submitted values and the claims the step does not show, links the provider account, and signs the user in. A password field on the step stores the password with the user. A claim that fails its property is left out. A changed unique value the provider verified is refused with `error.sso_verified_unique_value_changed`. A submitted unique value another user holds binds that user and routes `user_already_exists`. A taken value with no owner to bind gives `error.user_already_exists`. Values that fail the user schema only together give `error.sso_user_invalid`, and a required property the step does not collect gives `error.sso_user_cannot_be_created`. The login components translate the four new errors in English, German and Italian. The create flow and submit responses document more of the error codes they can return.

- [#1538](https://github.com/zitadel/nextgen/pull/1538) [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be) Thanks [@grvijayan](https://github.com/grvijayan)! - A step field can now carry `read_only`. On a step with `on_success: create_user_with_sso`, the engine sets it on a field prefilled from a unique claim the provider verified, because the submit refuses a changed value. `<zl-field>` gains a `readonly` attribute that renders the value read-only and still submits it, and the shipped login templates pass it through on text fields. A select field ignores `read_only`, as does a template that leaves it out, and the submit still refuses the change.

- [#1739](https://github.com/zitadel/nextgen/pull/1739) [`fa6d231`](https://github.com/zitadel/nextgen/commit/fa6d231def73a8c6a0f622ba27078feeeeb2abfe) Thanks [@vitorbari](https://github.com/vitorbari)! - Variables take a `kind` query parameter, `primary` or `preview`, in place of `environment_name`, and reads return each name's value per kind. A write without `kind` stores a plain value for both kinds, and a secret for `primary` only, removing the name's `preview` value. `GET /deployments/{deployment_id}/variables` returns the values a deployment froze. Until the server stores kinds, `kind=preview` and the deployment read answer `501`.

- [#1732](https://github.com/zitadel/nextgen/pull/1732) [`aa5271d`](https://github.com/zitadel/nextgen/commit/aa5271dacc01bc5402ea175689048f6080761020) Thanks [@muhlemmer](https://github.com/muhlemmer)! - Upgrading recreates the variables table and drops every stored variable: enter your variables again through `PATCH /variables` after the upgrade. The store now holds a value per target kind, `primary` or `preview`, and can freeze the values a deployment is created with as a set that later changes to the variables do not touch. The API reads and writes the primary values only until a preview value can be entered.

- [#1850](https://github.com/zitadel/nextgen/pull/1850) [`de4b98f`](https://github.com/zitadel/nextgen/commit/de4b98fad66214157ce20cd0d92de46b254fb792) Thanks [@muhlemmer](https://github.com/muhlemmer)! - The server now stores variables per kind, so `kind=preview` on the variable operations is served instead of answering `501`. A secret written without `kind` removes the name's `preview` value as the contract describes. A write after which one kind's variables would no longer fit in a single deployment is refused with `400 var.limit_exceeded`. Every value written or removed is recorded as a `variable.set` or `variable.removed` audit event carrying the kind, never the value.

### Patch Changes

- [#1492](https://github.com/zitadel/nextgen/pull/1492) [`9d41590`](https://github.com/zitadel/nextgen/commit/9d41590a70cd2282eb8bda8b76cbb78638ee535a) Thanks [@mridang](https://github.com/mridang)! - Add the `zitadel auth-method` commands, one per sign-in method: `auth-method password enable|disable`, `auth-method passkey enable|disable`, and `auth-method sso enable|disable --provider <name>`. `auth-method sso enable` takes `--provider google`, or `--provider custom` with `--slug`, `--display-name`, `--issuer` and optional `--scopes` for any other OpenID Connect provider. `zitadel auth-method sso disable` is new: it removes a provider from the schema and the login flows, and keeps its connection and credentials; a custom provider is named by its slug, as in `--provider acme-sso`. `zitadel sso enable` is removed; run `zitadel auth-method sso enable` instead, with the same flags. The commands change only local files, apart from `auth-method sso enable`, which also stores the provider's credentials on the project; `plan` and `apply` publish the schema and flow changes. Before writing or publishing anything, they refuse:

  - disabling a method that a login flow still asks for;
  - changing a method while a flow has errors that prevent checking it;
  - disabling the schema's last way to sign in, unless you confirm in a terminal or pass `--force` (meant for a schema whose users are only managed through the API);
  - enabling password on a schema without `x-identifier`;
  - editing a value that is not the shape these commands edit, or a schema that points at an external URL.

  The console's empty identity-provider list now tells you to run `zitadel auth-method sso enable`.

- [#1655](https://github.com/zitadel/nextgen/pull/1655) [`9502e4c`](https://github.com/zitadel/nextgen/commit/9502e4cbe961654d3365ba58ffcdb263ba26a6d1) Thanks [@fforootd](https://github.com/fforootd)! - The bootstrap user import (`--user-file`) no longer fails a replica that starts while another replica imports the same document. A unique violation that left the user in place is read as "already imported", the same way the import already treats the project, team and schema rows it creates. Several replicas starting together, for example one function instance per request from cold, all start.

- [#1420](https://github.com/zitadel/nextgen/pull/1420) [`1a46ed4`](https://github.com/zitadel/nextgen/commit/1a46ed42c668c172b6ffa7be6ce25ae683f7065d) Thanks [@bastionstack](https://github.com/bastionstack)! - Console: toasts take the popover surface, border and radius. A "Load more" that fails on the users, teams, projects or schemas list shows the error above the button. The route error screen shows the API's message. The users search field, the inline CLI commands on the sign-in and server-unavailable screens, and the remove-admin error use the shared components, and the schema drill-in, breadcrumb, colour section, project switcher and theme toggle buttons show the focus ring.

- [#1552](https://github.com/zitadel/nextgen/pull/1552) [`b3b0b28`](https://github.com/zitadel/nextgen/commit/b3b0b2888f0e64a4805f373a9835d8dc853add84) Thanks [@bastionstack](https://github.com/bastionstack)! - Console: every surface now uses the 8px corner radius. The Users and Teams headers are the title with the Add button beside it at every width; the search inputs are gone from the headers until there is a console-wide search. The user schemas list is a data table like the other resource lists, and the schema detail header carries the schema id and created date card, matching Login flows. The sign-in, claim and server-unavailable screens no longer draw a mark above their card.

- [#1812](https://github.com/zitadel/nextgen/pull/1812) [`1326cab`](https://github.com/zitadel/nextgen/commit/1326cab83c03b60edc7a7a26eeb98cbb4164d9c6) Thanks [@peintnermax](https://github.com/peintnermax)! - The console's user detail screen lists the identity provider accounts linked
  to the user on its Authentication tab, each by its connection's name and when
  it was linked, beside the existing passkey count. Before, the tab showed only
  passkeys, so a user who signs in through a provider looked as if they had no
  sign-in method.

- [#1952](https://github.com/zitadel/nextgen/pull/1952) [`2aa2a8c`](https://github.com/zitadel/nextgen/commit/2aa2a8cb16046bfd1f58e6a35681d3485cead799) Thanks [@fforootd](https://github.com/fforootd)! - The OpenAPI document now describes the requests a webhook sink set under
  `events.export` receives: one entry under `webhooks` per event type, each with
  the event JSON the server POSTs and how a delivery is acknowledged or retried.
  The API reference has a page per event type, under Event webhooks.

- [#1780](https://github.com/zitadel/nextgen/pull/1780) [`0415413`](https://github.com/zitadel/nextgen/commit/0415413a42e73622dddbab84e78f657c74b8599d) Thanks [@fforootd](https://github.com/fforootd)! - The permission store drops an index that its primary key already covered, so
  creating and deleting resources maintains one index fewer. On Postgres the
  upgrade removes the index without blocking reads or writes.

- [#1762](https://github.com/zitadel/nextgen/pull/1762) [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0) Thanks [@fforootd](https://github.com/fforootd)! - The API reference for `POST /sessions/exchange` now matches what the server answers when a handoff token cannot be exchanged — unknown, already exchanged, or expired: `400` with the code `sess.invalid_handoff_token`. It listed a `410 Gone` response that the server never sent; that response is removed, along with the `ExchangeHandoff410` and `ExchangeHandoff410Details` types in `@zitadel/api`. Code that waited for a `410` should check for the `sess.invalid_handoff_token` code instead.

- [#1829](https://github.com/zitadel/nextgen/pull/1829) [`2dc8586`](https://github.com/zitadel/nextgen/commit/2dc85864ead160b2fd2284bb7b870ed961cb7667) Thanks [@mridang](https://github.com/mridang)! - An SSO `return_target` whose path a browser or proxy could read as another host is now refused with `400 req.invalid`, and the sign-in callback checks the stored target again before redirecting.

- [#1864](https://github.com/zitadel/nextgen/pull/1864) [`c9fd392`](https://github.com/zitadel/nextgen/commit/c9fd392b132d5fd54e4a6e909ffd82ac711f9ae8) Thanks [@mridang](https://github.com/mridang)! - Give each directory its own local server and port, for the binary and the Docker runtime alike. `zitadel start` now keeps the port a directory already had, and otherwise takes the first free port from 8080, so two projects no longer compete for 8080. It checks that a port is free by trying to use it, not by parsing `lsof`, and it refuses an explicit `--port` that is taken instead of reporting another folder's server as its own. `zitadel console`, `zitadel setup` and the other commands only use the server named in the directory's own `.zitadel/local/runtime.json`, and no longer fall back to whatever answers on port 8080; when a directory has none, the error says to run `zitadel start` or to name a server with `--server`. `zitadel start` runs the server binary directly instead of through a wrapper, and `zitadel stop` now also stops a server whose recorded process has already died, and says plainly when a directory has no server to stop. `@zitadel/server` now exports `@zitadel/server/binary`, which finds the server binary for a platform, so the CLI and the wrapper share one list of platforms.

- [#1681](https://github.com/zitadel/nextgen/pull/1681) [`cba30e6`](https://github.com/zitadel/nextgen/commit/cba30e6df9d61cf399c9d3f7288d21e97c63dd88) Thanks [@grvijayan](https://github.com/grvijayan)! - When a flow step does not wire an outcome such as `user_not_found`, `<zitadel-login>` now shows a translated message instead of the outcome name, in every supported locale.

  The `step.error` value in the flow API changes with it. An unwired outcome now sends `error.user_not_found` for an unknown identifier, `error.user_already_exists` for an identifier of an existing account, `error.sso_user_not_found` for a provider account without a user, and `error.outcome_unhandled` for any other outcome. A value taken at account creation also sends `error.user_already_exists`. A custom login UI that checks `step.error` for an outcome name must check for these keys instead, and a custom message catalog needs entries for them.

  On a sign-up step that does not wire `user_already_exists`, the flow also clears the existing account it found. A corrected identifier starts clean, and a new passkey attempt cannot register on that account.

- [#1421](https://github.com/zitadel/nextgen/pull/1421) [`7fbd942`](https://github.com/zitadel/nextgen/commit/7fbd942580560ccab74d3fdd19b3e1eb6d922ee7) Thanks [@bastionstack](https://github.com/bastionstack)! - Tighten the login atoms. `<zl-field>` restores its initial `value` on form reset, as `<zl-select>` and `<zl-checkbox>` do, and takes an `aria-label` for inputs with no visible label. `<zl-alert>` lists its `detail` and `link` parts and slots in its manifest, so `<zitadel-login>` forwards them as `alert-detail` and `alert-link`. The package root exports `ZlPasskey`, `zlPasskeyManifest`, the passkey event detail types, `ZlFieldInputDetail`, `ZlSubmitDetail` and `SHIPPED_ICON_NAMES`, and `addEventListener` is typed for every `zl-*` event. The passkey pending status and its cancel button are spaced apart, the `<zitadel-logout>` menu takes its shadow and sizes from the design tokens, and the hosted login page's "Try again" button has its fill. Every input atom resets and restores through its `formValue`, so text a password manager writes straight into the native input clears on reset too, and an enclosing `<fieldset disabled>` disables the atoms as it does native controls.

- [#1724](https://github.com/zitadel/nextgen/pull/1724) [`9d17bdf`](https://github.com/zitadel/nextgen/commit/9d17bdfeafa334e0d0bff17f50f7590310ebaf01) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel-server migrate` no longer generates a master key. Migrations never use one, so running them, for example as a one-off job before a deployment, no longer leaves a throwaway `master-keys/master-key.pem` in the data directory or logs a warning about it. The server itself still generates a key on its first start when none is configured.

- [#1847](https://github.com/zitadel/nextgen/pull/1847) [`5f0e4cf`](https://github.com/zitadel/nextgen/commit/5f0e4cff968f4061fe479d7674957d733a030a2a) Thanks [@peintnermax](https://github.com/peintnermax)! - `GET /users/{user_id}/passkeys` answers a malformed `page_token` with
  `400 req.invalid` instead of `500 internal`, like the other list endpoints.

- [#1719](https://github.com/zitadel/nextgen/pull/1719) [`e3bdd66`](https://github.com/zitadel/nextgen/commit/e3bdd665bcc83b97ce6bfa36bb3bf9432cbd9b68) Thanks [@fforootd](https://github.com/fforootd)! - Setting a user's password from several requests at once no longer fails with an internal error. Each change now succeeds: the one that finishes last becomes the current password, and the ones it replaced stay in the password history. A password set while the server's clock reads earlier than the user's newest password, for example after a clock correction, now also becomes current instead of leaving the old one in place.

- [#2052](https://github.com/zitadel/nextgen/pull/2052) [`e49233f`](https://github.com/zitadel/nextgen/commit/e49233fd536fd1504242ff458a19af55d4d2a09e) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A login flow submission now must name an action the current step declares. Any other name, including an empty one and the outcome names `user_not_found`, `user_already_exists`, `sso_user_not_found` and `sso_authenticated`, is refused with 400 `flow.invalid_action` before the identifier is checked. Before, a client could send an outcome name as the action and take the route the step keeps for that outcome, for example reaching the end of the flow without proving a sign-in factor. Flow definitions, and the `@zitadel/config` validator, now reject a step action named after one of these outcomes; rename such an action before you apply the definition.

- [#2048](https://github.com/zitadel/nextgen/pull/2048) [`c6455d6`](https://github.com/zitadel/nextgen/commit/c6455d611d72b2604a252e9aa9d2920b0c76a5bd) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A login identifier submitted through a login flow now resolves only among the users of the flow's user schema, across all its revisions. A value held only by a user of another schema is reported as user not found, and the same value on another schema no longer makes the sign-in fail.

- [#1845](https://github.com/zitadel/nextgen/pull/1845) [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596) Thanks [@fforootd](https://github.com/fforootd)! - Update dependencies that have published security advisories. The server picks
  up the HTTP/2 and gRPC denial-of-service fixes, the OpenTelemetry exporter fixes
  (the log exporter's TLS settings, endpoint URLs in logs) and the
  `golang.org/x/crypto` SSH fixes. `@zitadel/cli` now requires `undici` 7.29.1 or
  later and `@zitadel/components` DOMPurify 3.4.16 or later, and the optional
  `@faker-js/faker` peer of `@zitadel/api` moves to `^10.5.0`.

- [#1869](https://github.com/zitadel/nextgen/pull/1869) [`1d51ac1`](https://github.com/zitadel/nextgen/commit/1d51ac103c20660c1d8497049d5f87085affed36) Thanks [@mridang](https://github.com/mridang)! - `GET /sessions/me` and every other authenticated endpoint now answer `500` instead of `401` when the server cannot read its token store, for example while the database is down. Only a credential the server judged and rejected, such as a malformed, expired or revoked one, still answers `401`.

- [#1680](https://github.com/zitadel/nextgen/pull/1680) [`13042d8`](https://github.com/zitadel/nextgen/commit/13042d8957738091ac428f28c7191f9b2e912697) Thanks [@livio-a](https://github.com/livio-a)! - A password submitted on a sign-in step with no user to check it against now re-renders the step with `error.sign_in_first` instead of failing with an API error. This happens on the `sso-conflict` step after going back to it from `sign_in`, or when a flow reaches it without binding the colliding user. A sign-in password is no longer kept in the flow state once it has been checked, or when there is no user to check it against. The login components translate the new error in English, German and Italian.

- [#1764](https://github.com/zitadel/nextgen/pull/1764) [`c095aa3`](https://github.com/zitadel/nextgen/commit/c095aa334f77b5b59b6f72baae22703cd7c5369d) Thanks [@mridang](https://github.com/mridang)! - A login step that offers sign-in providers now asks for `<step>.description.sso`
  instead of `<step>.description`, and the password step says "Enter your password
  or continue with your sign-in provider". A user who signed up with a provider
  no longer reads "Enter your password" above the provider buttons for an account
  with no password. Every other step has no wording of its own and shows its plain
  description. If you override a step's description in `locales` but not its `.sso`
  variant, your text is shown whether or not the step offers providers.

- [#1810](https://github.com/zitadel/nextgen/pull/1810) [`21f2136`](https://github.com/zitadel/nextgen/commit/21f21366b4980e4d019d48150b6f0ebcf84763b9) Thanks [@livio-a](https://github.com/livio-a)! - Users linked to a sign-in provider keep signing in after their user schema is republished. A user stays on the schema revision it was created under, and a flow runs against the newest revision, so every change to a schema used to end each existing provider sign-in in `409` with `flow.restart_required`. A provider account whose email (or another unique value) belongs to a user of an older revision now reaches the `user_already_exists` route instead of the same `409`. Revisions are now matched by the schema's `objectType`; a user of a different schema is still refused.

- [#1870](https://github.com/zitadel/nextgen/pull/1870) [`d9e88da`](https://github.com/zitadel/nextgen/commit/d9e88da6ce1806cc457ef8b96e65e7d8b22d10c5) Thanks [@mridang](https://github.com/mridang)! - A session cookie, bearer token or flow cookie whose header names an algorithm the server never issues, or a key id that cannot be a stored key id (control or non-ASCII characters, or over-long), is now refused with `401` before the key lookup instead of reaching the database. A well-formed key id the server does not hold still answers `401`.

- [#1396](https://github.com/zitadel/nextgen/pull/1396) [`af7fb91`](https://github.com/zitadel/nextgen/commit/af7fb9183b39c6b80e40cb0f48ee48f3c1b5effe) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Traced requests now show each database statement as its own span, so a slow
  request points at the statement that took the time. On PostgreSQL, running a
  query and waiting for a pool connection get their own spans too.

- [#1400](https://github.com/zitadel/nextgen/pull/1400) [`134bde6`](https://github.com/zitadel/nextgen/commit/134bde69875e8d3179cb765f2097edbafc4aced3) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Traced requests now show key resolution (with whether the key cache was hit), password hashing and checking, and the audit events written for the request, including the background flush that stores them.

- [#1397](https://github.com/zitadel/nextgen/pull/1397) [`ea60f0c`](https://github.com/zitadel/nextgen/commit/ea60f0ceecca9726833ab2f1c43f898e265f0f11) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Traced requests now show each service operation (for example `UserService.CreateUser`) as its own span, with the database statements it ran nested below it.

  The event retention purge and the event export shipper now start a trace for each run, sampled at the same ratio as requests, so their service operations and statements are traced too.

## 1.0.0-alpha.25

### Minor Changes

- [#1352](https://github.com/zitadel/nextgen/pull/1352) [`d821e91`](https://github.com/zitadel/nextgen/commit/d821e91a4f778b29a524c8a67129951795a16f8d) Thanks [@bastionstack](https://github.com/bastionstack)! - The console's branding preview runs in the selected project and shows the login in a chosen state.

  The preview now starts the flow of the project selected in the switcher rather than the console's own, so on a platform deployment it renders a customer project's flow beside that project's branding. A state selector beside the screen tabs shows the step as a visitor first sees it, with validation errors, with a submission error, loading, or on the success screen.

  `<zitadel-login>` gains `preview-state` for this. Set, the element starts the flow as usual, shows the served step in that state, and submits nothing. `preview-success-step` names the terminal step the success state paints, for a flow that does not end on the default `done`. The React `ZitadelLogin` takes both as `previewState` and `previewSuccessStep`. The terminal screen's heading is centred in its card.

- [#1348](https://github.com/zitadel/nextgen/pull/1348) [`8a90d87`](https://github.com/zitadel/nextgen/commit/8a90d879890dc83b136d528e60465c969a22ff74) Thanks [@bastionstack](https://github.com/bastionstack)! - The console gains a Settings → Profile screen. It shows the email address of the signed-in person, read-only, and is where Settings in the account menu now lands.

- [#1281](https://github.com/zitadel/nextgen/pull/1281) [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d) Thanks [@mridang](https://github.com/mridang)! - A flow step's `on_success` accepts `create_user_with_sso` alongside `create_user`, so a login flow that registers a user from an external identity can be authored, validated and stored. The engine handler is not wired yet: a step that reaches it fails with a flow integrity error naming the mutation rather than creating anything, and no flow can reach it while SSO submissions are refused.

- [#1365](https://github.com/zitadel/nextgen/pull/1365) [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1) Thanks [@grvijayan](https://github.com/grvijayan)! - A flow step offers at most 20 `sso_providers`. The flow definition API and
  the editor schema both reject a longer list. The render reads the step's
  whole slug set in one lookup instead of one per slug; the rendered step is
  unchanged.

  **Breaking:** creating a flow definition whose step lists more than 20
  provider slugs now fails with a 400. No shipped flow comes near the bound.

- [#1386](https://github.com/zitadel/nextgen/pull/1386) [`6821cc6`](https://github.com/zitadel/nextgen/commit/6821cc62356ef75cce936907d203470f35cd1a9a) Thanks [@grvijayan](https://github.com/grvijayan)! - An sso submission starts the external sign-in. `{action: "sso",
sso_provider_id, return_target}` on a step that offers `sso_providers`
  pins the connection at its newest revision, issues the single-use state
  record on the auth attempt and returns the `sso-redirect` step, whose
  `redirect_url` is the provider's authorize URL with `state`, `nonce` and,
  when the connection enables PKCE, an S256 code challenge. A `${{ NAME }}`
  `client_id` is filled from the project's variables. The response re-seals
  `_zflow` and adds the browser-binding cookie the callback checks. On every
  host except http loopback it is `__Host-_zsso` with `Secure`. When the
  request host is http loopback (local development, where Safari rejects
  `Secure`), it is `_zsso` with no `Secure`; the `__Host-` prefix is dropped
  because it requires `Secure`. In both cases the cookie is `HttpOnly`,
  `Path=/` and `SameSite=Lax`.

  The flow responses' `Set-Cookie` header is now declared as a list, one
  header line per cookie, `_zflow` first. Browsers never expose the header to
  script; the shape concerns server-side and generated non-browser clients.

  The submit request gains `return_target`, the page hosting the
  orchestrator where the flow resumes after the callback. It is required with
  action `sso`, and its origin must equal the request origin. A provider the
  engine cannot start a sign-in with re-renders the step with
  `error.sso_unavailable`, which the orchestrator localizes. The orchestrator
  sends its page URL, with the flow id set in the `flow` query parameter, as
  `return_target` on an sso submission.

  When the orchestrator resumes a flow handle, from the `flow` query
  parameter or from `resume-flow-id`, and the flow no longer resolves, it
  starts a new flow instead of showing a startup error, with a console
  warning naming the handle. This covers the return from an external sign-in
  after the flow cookie's window: the browser no longer sends the required
  cookie and the server refuses the request with 400.

- [#1369](https://github.com/zitadel/nextgen/pull/1369) [`214d8b2`](https://github.com/zitadel/nextgen/commit/214d8b299480e4eaa311ae241e39827740eb8104) Thanks [@vitorbari](https://github.com/vitorbari)! - Flow steps now tell the client how to tag password and identifier inputs for
  password managers and browser autofill.
  - **Identifier and password fields carry an `autocomplete` token.** The
    identifier your user schema designates gets `username`, including when it is
    an email address — that is the token a password manager pairs with a
    password. A password gets `current-password` where it is verified and
    `new-password` where a new one is saved. Every other field carries none.
  - **A password step carries the identifier collected before it.** When a step
    asks for a password but not the identifier, it also returns the identifier
    from the earlier step, so one form can hold both and a manager saves them as a
    single credential.

  Both come from the schema designation and the flow's purpose, so renaming the
  identifier property or a step no longer changes which tokens appear. The bundled
  login UI adopts them separately.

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

- [#1382](https://github.com/zitadel/nextgen/pull/1382) [`7897a77`](https://github.com/zitadel/nextgen/commit/7897a77cd7963591827bf1427574f0bb0b2df827) Thanks [@wim07101993](https://github.com/wim07101993)! - Passwords are now Unicode-normalized (NFC) before they are hashed or checked, so a user signs in with the same characters however their keyboard composed them. A password can be at most 64 characters, counted as Unicode characters rather than bytes, and is never truncated. Setting an empty or longer password fails with `user.password_empty` or `user.password_too_long` (400) instead of being accepted. Projects that hash with bcrypt also get `user.password_too_long` for a password over bcrypt's 72-byte limit, where they previously got a 500.

- [#1363](https://github.com/zitadel/nextgen/pull/1363) [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e) Thanks [@wim07101993](https://github.com/wim07101993)! - Remove `is_change_required` from `PUT /users/{user_id}/password`. It was stored but never enforced at login, so it had no effect. Requests that still send it are accepted and the field is ignored.

- [#1359](https://github.com/zitadel/nextgen/pull/1359) [`c8f5f70`](https://github.com/zitadel/nextgen/commit/c8f5f7041e4e231d016f60dc0cce9823765903d3) Thanks [@grvijayan](https://github.com/grvijayan)! - Render a flow step's `sso_providers` from the identity provider connections
  it names. The definition keeps a list of connection slugs; every render
  resolves each slug at its newest revision and emits `{id, name, template}`
  from the connection's `slug`, `display_name` and `template`, in the step's
  order. A connection without `template` renders `template: ""`. A slug with
  no connection in the project is dropped from the rendered step and logged.

- [#1309](https://github.com/zitadel/nextgen/pull/1309) [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9) Thanks [@livio-a](https://github.com/livio-a)! - State-changing requests authenticated by the Console session cookie are now protected against cross-site request forgery. A cross-site browser request is refused with `403 auth.csrf_invalid`, and every such write except sign-out and the `POST …/query` reads must also send the session's token (from the new `GET /sessions/me/csrf`) in the `X-Zitadel-CSRF` header; the code is listed in each affected operation's default error responses. Requests made with a project secret are unaffected. The generated client adds the header automatically once `setApiCsrfToken` is set, and only to requests for the origin the token was issued for (the page's own by default). On a refusal it asks `setApiCsrfRejectionHandler` for a fresh token and retries once with it, so a write survives the session being renewed in another tab; an app returns no token when someone else is signed in now, and the write is then not retried. `zitadel setup` sends it when it claims a project for the local admin.

- [#1372](https://github.com/zitadel/nextgen/pull/1372) [`b208b0c`](https://github.com/zitadel/nextgen/commit/b208b0c7635b7c146c0fa7294ead08c92eba6cd2) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A sign-in provider account with no linked user can now get one automatically when the connection keeps `provisioning.creation` at `auto` (the default). The flow first checks whether one of the provider's unique details, such as the email, already belongs to a user. If it does, the flow binds that user and raises `user_already_exists`, the same outcome a typed registration collision raises, so the user signs in with a factor they already have; nothing is linked, and the provider's details are not kept. If that user belongs to another user schema than the flow's, the flow ends in `409` with `flow.restart_required` instead. If no user holds one, and the provider sent every required property of the user schema, with every required unique one verified, the flow creates the user and links the provider account in one step, then raises `sso_authenticated`. Otherwise the flow raises `sso_user_not_found` and keeps the provider's details, so a registration step can collect what is missing. When the step cannot route `user_already_exists` for a collision, or `sso_authenticated` for a new user, nothing is written and the step is shown again with `error.sso_unavailable`. The same applies when a collision bound on an earlier request reaches a step that cannot route `user_already_exists`. Known limitation: claim mapping fills top-level properties only, so a user schema with a required nested object always falls back to `sso_user_not_found`, and so does a schema that uses composition (`allOf`, `anyOf`, `oneOf`, `not`, `if`/`then`/`else`, `dependentRequired`, `dependentSchemas`) or a `$ref` at any depth, because only plain `required` lists are evaluated. Claims the connection maps for properties the user schema does not define are not stored. The events API gains `idp.identity_link.created`, raised when automatic creation links a provider account to the new user; its payload carries the connection id and the user id, never the provider subject or claims.

- [#1478](https://github.com/zitadel/nextgen/pull/1478) [`9b7b4b2`](https://github.com/zitadel/nextgen/commit/9b7b4b2268b968b03752393850c28d047eca13cc) Thanks [@grvijayan](https://github.com/grvijayan)! - The server now answers the sign-in provider's redirect. The route is `GET /__nextgen/idp/callback`, also served as `/idp/callback` because a scaffolded app's SDK proxy strips its prefix before forwarding. The route consumes the single-use state record, checks the binding cookie the submit set, exchanges the code at the connection's token endpoint with PKCE, validates the `id_token` against the stored nonce, reads the claims, and stores the outcome on the auth attempt. The browser is sent back with `303` to the `return_target` of the submission, where `GET /flow/{id}` resolves the identity. The client secret is resolved from the project's secret variables through the connection's whole-value `${{ NAME }}` reference; a literal value or a plain variable is refused, and the value is never logged. When the provider answers with an error, the step the sign-in started from is shown again with `error.sso_cancelled` for `access_denied` and `error.sso_failed` for everything else; exchange, configuration, and server-side failures show `error.sso_failed` the same way, with the cause in the server log only. The outcome is recorded in the events stream as `auth.sso.authorization.failed` for the provider's error response, `auth.sso.exchange.failed` for a failure after a code arrived, or `auth.sso.exchange.succeeded`; a succeeded exchange is not a sign-in, since the identity may still match no account. An unknown, expired, or replayed state is answered with a uniform static error page, whatever the shape of the failure. A request without the right binding cookie gets the same page and does not consume the state, so the browser that owns the cookie can still finish. Request logs redact the `code` and `state` query values, and the redirect and the error page carry `Cache-Control: private, no-store`.

- [#1371](https://github.com/zitadel/nextgen/pull/1371) [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A flow now resolves the identity a sign-in provider returned. When the provider's account is already linked to a user, `GET /flow/{id}` signs that user in: the response carries the terminal step and the handoff token. When the connection sets `provisioning.creation` to `disabled` and the account has no user, the step is shown again with `error.sso_creation_disabled`. A step whose stored definition cannot route `sso_authenticated` (a definition written before validation refused it) is shown again with `error.sso_unavailable` instead. A provider account that belongs to a user the flow cannot continue with ends in `409` with `flow.restart_required`. So does a `GET /flow/{id}` or a submit on a flow whose auth attempt expired or was already handed off. Flow definitions refuse `purpose` or `action` on the `sso_authenticated` and `sso_user_not_found` transitions. `GET /flow/{id}` renews the flow cookie only when it resolved the provider's identity, clears it when the flow completes, and otherwise leaves it unchanged, so a reload cannot roll back a submit. Starting a flow, `GET /flow/{id}` and submit now answer with `Cache-Control: private, no-store`, because a step can carry the single-use handoff token. Sessions list a new `sso` factor method. Issuing a challenge (`POST /auth_attempts/{id}/challenges`) takes its own method enum, which leaves `sso` out: an SSO sign-in starts from a flow step. The SSO transition outcomes are renamed: `callback` is now `sso_authenticated` (required on a step that offers `sso_providers`) and `identity_unknown` is now `sso_user_not_found`. Rename these keys in your flow definitions. `user_already_exists` keeps its name and is shared with the typed collision.

### Patch Changes

- [#1339](https://github.com/zitadel/nextgen/pull/1339) [`e37bdec`](https://github.com/zitadel/nextgen/commit/e37bdec037ef579a3069b566bf9aae96dd55351d) Thanks [@peintnermax](https://github.com/peintnermax)! - The console's detail screens for users, teams and project settings now share one layout: the same page spacing, an icon beside every title, and the same card for the resource's id and creation date, which the login flow screen uses as well. A long title, such as a user's email address, now wraps on a phone instead of widening the page.

- [#1330](https://github.com/zitadel/nextgen/pull/1330) [`69dee53`](https://github.com/zitadel/nextgen/commit/69dee53995312c9c09714967e71a3cd37632750b) Thanks [@mridang](https://github.com/mridang)! - Fix `next_page_token` on list endpoints so it is absent on the final page, as documented. Previously a token was returned whenever a page came back full, so when the total number of results was an exact multiple of the page size the last page still carried a token whose follow-up page was empty. List queries now look one row ahead within the same query (no extra round trip) and emit a token only when a further row actually exists.

- [#1429](https://github.com/zitadel/nextgen/pull/1429) [`7f95a7b`](https://github.com/zitadel/nextgen/commit/7f95a7b8edb55d7f15c1192f4567a74ee0be7195) Thanks [@bastionstack](https://github.com/bastionstack)! - Make the local journey work when the app lives inside the directory `zitadel start` ran in, and say how to continue after setup.

  `zitadel setup` and `zitadel console` now find the local admin in the working directory or the nearest parent that has one. When a local server has no local admin on that path, setup warns that the project is not attached to a team and that the local console will not list it, and says which directory to run from. The closing box from setup says to open a second terminal for further commands, and lists `zitadel console` once the project is owned by the local admin. The scaffolded README says the same about the second terminal.

  In the console, the project's Admins section tells an owner that they have admin access as a member of the project's owning team, and an empty list reads "No additional admins have been added."

- [#1328](https://github.com/zitadel/nextgen/pull/1328) [`dc201e9`](https://github.com/zitadel/nextgen/commit/dc201e9e43fc7f4a969c592fc849a05692795675) Thanks [@mridang](https://github.com/mridang)! - Ordering a list endpoint by a filter-only field (a computed predicate that has no sortable value, such as the session `has_verified_factors` state) now fails with a typed, self-explanatory error instead of crashing the request. The rule is enforced at the schema layer, so it holds across every dialect.

- [#1402](https://github.com/zitadel/nextgen/pull/1402) [`c363d18`](https://github.com/zitadel/nextgen/commit/c363d1809bf2b8032178ea04e031d50cc365f71b) Thanks [@grvijayan](https://github.com/grvijayan)! - Flow definition validation now refuses an action named `sso`, on the server
  and in `@zitadel/config`. The engine treats a submission with that action as
  an external sign-in, so a navigate action of that name validated and then
  failed every submission with `flow.invalid_action`. An sso submission on an
  attempt that is already handed off answers `409` with
  `att.already_handed_off` instead of `500`.

- [#1316](https://github.com/zitadel/nextgen/pull/1316) [`82ea394`](https://github.com/zitadel/nextgen/commit/82ea394d969cedff0cfe5f9902f24f1b34042910) Thanks [@livio-a](https://github.com/livio-a)! - A Console session now needs read access to the whole target project to expand a user's teams or lifecycle owner team on `POST /users/query`, to filter on `team_id` there, or to pass `team_id` to `GET /users/{id}`. A session whose grant reaches only part of the project still gets the filtered list and the users it may read, but these membership reads are refused with `403 user.permission_denied`. Requests made with a project secret are unaffected.

- [#1357](https://github.com/zitadel/nextgen/pull/1357) [`fba561b`](https://github.com/zitadel/nextgen/commit/fba561b67cfb771c0f72c4e293793e4ab86db284) Thanks [@livio-a](https://github.com/livio-a)! - The console's user detail page shows a user's passkeys again when you are signed in. `GET /users/{user_id}/passkeys` now accepts the console session as well as a project secret, so the Passkey row no longer reads "Could not be loaded".

- [#1363](https://github.com/zitadel/nextgen/pull/1363) [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e) Thanks [@wim07101993](https://github.com/wim07101993)! - The server now keeps a user's previous passwords, as hashes, whenever the password changes, so a password policy can later refuse a password the user already used.

- [#1486](https://github.com/zitadel/nextgen/pull/1486) [`392ee8a`](https://github.com/zitadel/nextgen/commit/392ee8affea25752ab4cd8b7335b4f7ba83c76ce) Thanks [@grvijayan](https://github.com/grvijayan)! - A sign-in step reached through `user_already_exists` now always checks the password. Before, the check was skipped when an earlier step in the flow declared an `on_success` mutation, such as `create_user` on the registration step that raised the collision. That mutation never runs on a collision, so the flow could sign in to the existing account with any password. A wrong password now shows the step again with `error.invalid_credentials`.

## 1.0.0-alpha.24

### Minor Changes

- [#1319](https://github.com/zitadel/nextgen/pull/1319) [`5bac207`](https://github.com/zitadel/nextgen/commit/5bac20773092ea9a9d807c13bd423c70ecea56e6) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add the identity provider connection endpoints: `POST /idps` creates a
  connection for a new slug (201) or appends a revision to the existing one
  (200), with the document validated against `idp-connection.json` before it
  is stored and the identity fields (`protocol`, `subject_claim`, OIDC
  `issuer`, OAuth2 `token_endpoint` and `userinfo_endpoint`) fixed for the
  life of the connection. `GET /idps/{id}`, `POST /idps/query` (filter and
  sort by `slug` and `created_at`), `GET /idps/{id}/revisions` and
  `GET /idps/revisions/{revision_id}` read them. Writes emit `idp.created`
  and `idp.updated` audit events.

- [#1299](https://github.com/zitadel/nextgen/pull/1299) [`d05fa4c`](https://github.com/zitadel/nextgen/commit/d05fa4cc2ae9063b84e1967c3e4e91e0145c6400) Thanks [@peintnermax](https://github.com/peintnermax)! - Choose the project you are working on in the console's project switcher. Teams, users, user schemas, login flows, branding and the project's own settings all follow the selected project, and the selection is part of the URL, so it survives a refresh and a shared link. With a single project the console selects it for you; with several, it opens the Projects overview so you can pick one.

  The sidebar lists Projects first, then the selected project's screens; the switcher's "All projects" link opens Projects too. A project's name and admins are under "Project settings" in the sidebar. Links to `/projects/{id}` still work: they open that project's settings with it selected.

- [#1319](https://github.com/zitadel/nextgen/pull/1319) [`5bac207`](https://github.com/zitadel/nextgen/commit/5bac20773092ea9a9d807c13bd423c70ecea56e6) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Request decode errors keep the normalized `req.invalid` message and now
  carry `details.fields`: the dotted paths of the fields the request
  validation rejected, names only, never values or decoder text. For map
  fields the last path element is the client's own key.

- [#1215](https://github.com/zitadel/nextgen/pull/1215) [`91b1eb6`](https://github.com/zitadel/nextgen/commit/91b1eb653fc00633cf64e9d93c9edf73e3687933) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be deployed to environments over the API.

  `POST /deployments` makes a release live on an environment, atomically: when the call returns, the environment runs the named release and an immutable record of the act exists; on any failure nothing changes. Deploying, promoting and rolling back are all this call — `reason` says which, defaulting to `deploy`, and a promotion records the environment it came from. The record keeps ids and timestamp top-level; the why-and-who (`reason`, a free-form `message`, `source_environment_id`, `deployed_by`, `deployed_by_type`) rides in a `metadata` object, every field optional. Idempotent on the running release: deploying what the environment already runs changes nothing and answers `200` with the deployment that made it live, so a re-run of `zitadel deploy` on unchanged content is a no-op end to end. An optional `expected_current_deployment_id` guards against racing another deploy: a mismatch answers `409` carrying the actual current deployment and release.

  `GET /deployments` lists the log newest first — filtered to one environment, the first row is its current deployment — and `expand: ["release"]` embeds the release each deployment made live (requires `release.read`). `GET /deployments/{deployment_id}` reads one record. Environment reads now carry `current_deployment` alongside the identity, `null` until something is deployed.

  Every deployment is recorded in the audit stream as `deployment.created`, by ids rather than names, so the trail survives environment renames and deletes.

- [#1324](https://github.com/zitadel/nextgen/pull/1324) [`331b826`](https://github.com/zitadel/nextgen/commit/331b826ebe1f3354817edc2685a63ecbd63d4a56) Thanks [@mridang](https://github.com/mridang)! - A successful `PATCH /users/{user_id}` or `PATCH /users/me` now emits a `user.updated` wide event in the same transaction as the write, carrying the touched attribute keys (and `x-audit` values, same rule as `user.created`). The event is served as a typed member of the `GET /events` union.

- [#1176](https://github.com/zitadel/nextgen/pull/1176) [`db15426`](https://github.com/zitadel/nextgen/commit/db154268d9610833e15860b7358a626c8b2315d0) Thanks [@wim07101993](https://github.com/wim07101993)! - Let a project choose the method its passwords are hashed with (ADR 029 §Hashing). `PATCH /projects/{project_id}` takes a `password_hash` of an algorithm and its cost parameters, and `null` hands the project back to the server default. Verification is unchanged and deployment-wide, so stored passwords keep working across a change; only the next password written moves. A method is accepted only if the deployment can verify it and its cost sits inside the configured limits, which now cover scrypt, pbkdf2 and sha2 as well as bcrypt and argon2.

- [#1303](https://github.com/zitadel/nextgen/pull/1303) [`e61c854`](https://github.com/zitadel/nextgen/commit/e61c8545f06ce9ebe25e7f2e0d344cb6f8efb0d0) Thanks [@livio-a](https://github.com/livio-a)! - `POST /users/query` takes an optional `project_id`, so a Console session can list the users of the project it selected rather than only those of the project it signed in to. Without it, the credential's own project is listed, as before. In the generated client, `queryUsers` gains a `params` argument before the fetch options: move options passed second to the third argument.

- [#1302](https://github.com/zitadel/nextgen/pull/1302) [`a0e642d`](https://github.com/zitadel/nextgen/commit/a0e642d6675f13724e9ee33aacc068ae61d2ff9b) Thanks [@livio-a](https://github.com/livio-a)! - User create, get, and delete, team create and update, and the schema, login flow, and branding reads accept a Console session cookie as the signed-in user, so the embedded Console's management screens load without a project secret.

- [#1305](https://github.com/zitadel/nextgen/pull/1305) [`f2e81dd`](https://github.com/zitadel/nextgen/commit/f2e81dd84af7e47c06c084365dea983ee59a305b) Thanks [@livio-a](https://github.com/livio-a)! - A Console session can open users, teams, schemas, login flows, and branding by id in any project it holds a grant on, not only in the project it signed in to. `GET /schemas/{id}` takes an optional `project_id`, because schema ids are unique per project only; without it an id that exists in several projects resolves in the caller's own project. Project secrets still resolve ids in their own project only.

- [#1306](https://github.com/zitadel/nextgen/pull/1306) [`ed64c1d`](https://github.com/zitadel/nextgen/commit/ed64c1d4d66b53501516a1456e364fc99022f07f) Thanks [@livio-a](https://github.com/livio-a)! - A Console session can expand a user's teams and lifecycle owner team, and filter users by team, on `POST /users/query`. It used to be refused because a session carries no scopes; it is now allowed once the session may list the project's users, so the Console's Team column shows for signed-in operators.

### Patch Changes

- [#1332](https://github.com/zitadel/nextgen/pull/1332) [`6524178`](https://github.com/zitadel/nextgen/commit/6524178cc74251da3d454451fdef45063fabce86) Thanks [@bastionstack](https://github.com/bastionstack)! - The `README.md` that `zitadel branding eject` writes into `.zitadel/branding/` now describes `branding.json` as it behaves: `layout` is not read by the shipped login template, fonts are set with `typography.font_family` and `typography.font_url`, `zitadel plan` probes `logo_url` and `hero_url`, `{% mandatory_gates %}` restores missing required fields and the primary action, and the "Secured with Zitadel" mark is always shown and can be placed with an anchor in the template. The `layout`, `hero_url`, `typography.font_url` and `theme` descriptions in the API reference and editor schema say the same, as does the `zitadel plan` error for a missing `{% mandatory_gates %}` tag.

- [#1334](https://github.com/zitadel/nextgen/pull/1334) [`565427b`](https://github.com/zitadel/nextgen/commit/565427b39ba7ab8d1006778944d1e20aef99e93c) Thanks [@peintnermax](https://github.com/peintnermax)! - The console no longer selects a project you cannot manage. When you open it without a project selected, it picks your only project, or asks you to choose on the Projects screen. It no longer falls back to the project the console signs into, which on a deployment with a platform project is the platform project: after a claim, the console used to land there and answer "unauthorized" on Project settings.

- [#1307](https://github.com/zitadel/nextgen/pull/1307) [`2056c37`](https://github.com/zitadel/nextgen/commit/2056c37515fbad31b5100e0f84d7b94cfc68f191) Thanks [@livio-a](https://github.com/livio-a)! - The Console's "Console API not authorized" screen no longer tells operators to check a development proxy secret. Every management call the Console makes is authorized by the signed-in person's session and their grants on the project, the same in development as in the embedded build.

- [#1288](https://github.com/zitadel/nextgen/pull/1288) [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45) Thanks [@mridang](https://github.com/mridang)! - Encode path parameters in the generated API client, so any id the API accepts can be fetched. Schema ids are the case that hit today: a schema's id is its `$id`, usually a URL such as `https://nextgen.com/api/schemas/default-human-user.json`. Sent raw, the `//` collapsed on a redirect and the request 404'd, so `zitadel schemas get <id>` failed for every URL id and the console's user list silently dropped its schema columns. `zitadel schemas get` also stops guessing what an id looks like: it used to read anything without `sch_` or `://` as an object type, which sent ids like `urn:example:human` down the wrong path. It now asks the server, and falls back to the object-type lookup only on a 404. Setup reconciliation and `apply`/`plan` schema fetches used to encode the id themselves to work around the same bug; that is gone, so the client encodes exactly once rather than sending `%25` for every delimiter.

- [#1325](https://github.com/zitadel/nextgen/pull/1325) [`5226076`](https://github.com/zitadel/nextgen/commit/5226076ce7bbb117d84c9ab15028eb1aa3dedbd6) Thanks [@mridang](https://github.com/mridang)! - Fix descending keyset pagination on `GET /events`: newest-first listings (`order=desc`) failed on the second page with a cursor/order mismatch, because the page cursor did not carry its sort direction. Paging through an `order=desc` result now works across every page.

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

- [#1351](https://github.com/zitadel/nextgen/pull/1351) [`d89916b`](https://github.com/zitadel/nextgen/commit/d89916b05a9e020963d105de614be440c44f99d1) Thanks [@grvijayan](https://github.com/grvijayan)! - The single-use state that links a social login back to its login attempt now keeps the OIDC nonce as issued instead of as a hash, so the callback can hand it to the id_token check. Nothing changes for users until social login ships.

- [#1301](https://github.com/zitadel/nextgen/pull/1301) [`2aafc3a`](https://github.com/zitadel/nextgen/commit/2aafc3ab9cb0e0498d4993689f52308b3448fbcf) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Prepare the server for social login: it can now issue and consume the single-use state that links a sign-in with an external identity provider back to the right login attempt. Nothing changes for users until social login ships.

- [#1321](https://github.com/zitadel/nextgen/pull/1321) [`2a625ba`](https://github.com/zitadel/nextgen/commit/2a625ba79b1dab543892c4a5f3a48aa9d3b2d219) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The server can now remember which user an account at an external identity provider belongs to, so a returning sign-in through that provider finds the same user instead of a stranger.

## 1.0.0-alpha.23

### Major Changes

- [#1121](https://github.com/zitadel/nextgen/pull/1121) [`583a8ed`](https://github.com/zitadel/nextgen/commit/583a8ed0c6142539539eb6e082de8dbfe11a3246) Thanks [@grvijayan](https://github.com/grvijayan)! - Remove `PUT /flow_definitions/{id}` and `DELETE /flow_definitions/{id}`. A
  flow definition is an immutable revision: publish a new one with
  `POST /flow_definitions` to change it. Nothing emits `flowdef.updated` or
  `flowdef.deleted` any more; both stay in the events API so stored rows
  keep decoding.

### Minor Changes

- [#1180](https://github.com/zitadel/nextgen/pull/1180) [`df8870e`](https://github.com/zitadel/nextgen/commit/df8870e2b62b464ac917ad5ef277eeacb8399293) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add `PATCH /users/{user_id}` and `PATCH /users/me` to the API: partial attribute updates with null-deletes, validated as a whole against the user's schema, with an optional schema move on the management endpoint.

- [#1284](https://github.com/zitadel/nextgen/pull/1284) [`411363c`](https://github.com/zitadel/nextgen/commit/411363c918475bf64fe4064cc6e6118088d5f50c) Thanks [@peintnermax](https://github.com/peintnermax)! - Project roles are now additive: `admin` implies `editor`, which implies `viewer`, never the reverse. An existing `viewer` grant no longer passes editor or admin checks. Creating a grant now requires `admin` on the project. `GET` and `PATCH /projects/{id}` accept a signed-in session for a person who holds a grant on the project.

- [#1241](https://github.com/zitadel/nextgen/pull/1241) [`f8c5a24`](https://github.com/zitadel/nextgen/commit/f8c5a24aa87015e722f2f6ecfb276b839d46f4de) Thanks [@wim07101993](https://github.com/wim07101993)! - Deleting a team that still owns a project is refused with `409 team.owns_project` instead of deactivating it and leaving the project without an owner. The `deleteTeam` contract carries the new status and error code.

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

- [#1247](https://github.com/zitadel/nextgen/pull/1247) [`05b09cd`](https://github.com/zitadel/nextgen/commit/05b09cde4d1be0b029ae9a4f0c337835525bc2c8) Thanks [@bastionstack](https://github.com/bastionstack)! - The console has a branding screen.

  The branding in use sits beside a live preview of the project's own login: the real `<zitadel-login>` against a real flow, so what a customer checks their colours on is the flow their project actually serves rather than a mock of it. The panel reads the published revision and counts the contrast pairs it fails per theme; the values are changed in the project configuration.

  Editing in the console, publishing, restoring the maintained design, and the per-state previews come next.

- [#1189](https://github.com/zitadel/nextgen/pull/1189) [`45b3cc0`](https://github.com/zitadel/nextgen/commit/45b3cc0d242d8ce8480d6e7f22271cb841e7838f) Thanks [@bastionstack](https://github.com/bastionstack)! - Show login flows in the Console. The directory lists each flow with its purposes, steps, and user schema, and opening one shows its steps and the JSON or YAML definition to apply with the CLI.

- [#1167](https://github.com/zitadel/nextgen/pull/1167) [`099d660`](https://github.com/zitadel/nextgen/commit/099d66095c7ec8d0d4e21b7b96c4120b31ac5a80) Thanks [@bastionstack](https://github.com/bastionstack)! - Manage who administers a project from the console, on the project's own page (`/projects/{id}`). An Admins section below the project's details lists everyone with a grant on that project, adds an admin by email address, and removes that access again. Every request it makes is scoped to that project.

  Adding by email address never says whether the address belongs to anyone: the console shows the same message every time ("If the user exists in our system, they have been granted access to your project."). Access only lands for somebody who has already signed up; the new admin shows up in the list when it does.

  The console root lands on Teams, which is where the claim flow hands a project, and `/settings` shows an empty Settings view until the first account setting is built.

- [#1151](https://github.com/zitadel/nextgen/pull/1151) [`426515d`](https://github.com/zitadel/nextgen/commit/426515d07fe78b889834c0c87b80e2d25acd312c) Thanks [@wim07101993](https://github.com/wim07101993)! - The server can now be told to refuse to start rather than generate a master key. Pass `--disable-master-key-generation`, or set `server.generate_master_key: false` / `NEXTGEN_SERVER_GENERATE_MASTER_KEY=false`; a start that finds no key in `server.master_keys` and no key file in the master key directory then fails with an error naming the directory it searched. Generation stays on by default, so a first local start still needs no configuration. Turn it off wherever the data directory is not durable: without it every instance mints its own key, and a project key wrapped by one instance cannot be unwrapped by the next. The server also warns when `NEXTGEN_SERVER_MASTER_KEYS_*` variables are set, which never reach the configuration because master keys are keyed by key id and environment variables cannot populate map keys.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - The branding and flow definition editor schemas now flag what the server rejects: asset URLs that carry `user:password@`, `typography.font_url` without `typography.font_family`, a terminal step that also collects or acts, a step that does nothing, `sso_providers` without a `callback` transition, and a transition that sets both `purpose` and `action`. The API client's Zod schemas reject credentials in branding asset URLs, and `zitadel plan` measures asset URL length in bytes, as the server does.

- [#1246](https://github.com/zitadel/nextgen/pull/1246) [`b2db632`](https://github.com/zitadel/nextgen/commit/b2db63253e44cdc71c481ee3f5993c23e7224fef) Thanks [@vitorbari](https://github.com/vitorbari)! - `GET /flow_definitions` takes a `revisions` parameter, matching `GET /schemas`: `all` (the default) keeps returning every revision, and `latest` returns the newest revision of each `name` — one row per flow. A `page_token` is bound to the mode it was issued in and is rejected by the other, and the console's login-flows directory now shows one row per flow rather than one per published revision.

- [#1260](https://github.com/zitadel/nextgen/pull/1260) [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8) Thanks [@mridang](https://github.com/mridang)! - A flow step now names the identity providers it offers by connection slug: `"sso_providers": ["google"]` instead of `[{ "id": "google", "name": "Google", "template": "google" }]`. The connection under `.zitadel/idps/` owns the display name and template, so renaming a provider there reaches every step without editing the flow. The flow definition API, the editor schema and stored revisions all take the slug list together, and revisions stored with the object form still load, each object read as its `id`. The step the login page receives is unchanged and still carries `{id, name, template}` objects.

  **Breaking:** creating a flow definition with `sso_providers` objects now fails with a 400, and a definition read back lists slugs instead of objects. Send the connection slug in place of each object. No shipped flow uses `sso_providers` and the engine does not act on it yet, so nothing that works today stops working.

- [#1196](https://github.com/zitadel/nextgen/pull/1196) [`816abec`](https://github.com/zitadel/nextgen/commit/816abec2d26e7db3a1a1c50ea7d8085b6b3e7af9) Thanks [@mridang](https://github.com/mridang)! - Validate flow definitions and branding revisions against the same rules the editor schema already enforced: unknown fields are rejected, step names must be lowercase identifiers, audience ids and step fields must be unique, action names must be non-empty, and asset URLs must be https (or loopback http for local development). Runtime steps now describe their actions with a separate schema, so the engine-injected `back` action is no longer accepted in a flow definition.

- [#1192](https://github.com/zitadel/nextgen/pull/1192) [`a9dabbc`](https://github.com/zitadel/nextgen/commit/a9dabbc269b6c9fc899f11dca944e8040be939be) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Callers can create grants by user identifier or team name, not only by id. Create, get, and list name the bound person as `user` (`user_id`) or `team` (`team_id`) and drop `principal_type` / `principal_id`. `expand: ["principal"]` adds extra fields on that same object. Creating by identifier always returns 201 except self-grant; it does not reveal whether the address matched.

- [#1265](https://github.com/zitadel/nextgen/pull/1265) [`4e61fd2`](https://github.com/zitadel/nextgen/commit/4e61fd2b0c4227276588f5c47c783e4ffb91b2fb) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Answer `POST /grants` by `user.identifier` with 202 and no body on every outcome, so a hit, a duplicate, a miss and an ambiguous lookup are one response and nothing about the address leaks. Keep 201 for the `user.user_id` and team locators, whose body carries only `user.user_id` or `team.team_id`; read the grant back with `GET /grants/{id}` for identifier and display. Reject granting your own user with `grant.invalid` by `user_id` as well as by `identifier`.

- [#1156](https://github.com/zitadel/nextgen/pull/1156) [`84d1c4b`](https://github.com/zitadel/nextgen/commit/84d1c4b7dc636dc4439c0ee7a21eee8ecad44f36) Thanks [@grvijayan](https://github.com/grvijayan)! - Social login gets its configuration contracts. `zitadel setup` now copies two more dialect files into `.zitadel/meta/`: `idp-connection.json`, the schema for a provider connection file, and `sso-auth-method.json`, the shape of the `sso` slot in a user schema. A user schema with `sso.enabled: true` must now list the connection slugs its users may sign in with under `sso.providers`, and a disabled slot must not carry the list. In a flow definition, `identity_unknown` is a reserved transition outcome that switches a login flow to register when a provider returns an unknown user.

- [#1217](https://github.com/zitadel/nextgen/pull/1217) [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea) Thanks [@grvijayan](https://github.com/grvijayan)! - The identity provider connection endpoints are now part of the API contract, and the generated clients carry them.

  `POST /idps` creates or revises a connection document. If the slug does not already exist, a new connection is created. If a connection with that slug already exists, a revision is created. `POST /idps/query` pages through a project's connections. `GET /idps/{id}` reads one connection at its newest revision. `GET /idps/{id}/revisions` lists a connection's revisions newest first. `GET /idps/revisions/{revision_id}` reads one revision.

  The request and response bodies mirror the `idp-connection.json` schema, so a connection is typed the same way in a client as it is in a `.zitadel/idps/<slug>.json` file.

  No handler ships yet. Until the handlers ship, calling one of these endpoints returns 500 with the `internal` code.

- [#1243](https://github.com/zitadel/nextgen/pull/1243) [`85fb5ab`](https://github.com/zitadel/nextgen/commit/85fb5abc1edd8699b86898e57d31c4938a6228a5) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add `GET /users/me/projects`: the list of projects the signed-in person can act
  on. It answers from the grants they hold, either directly or through a team they
  belong to, so the list spans projects instead of being pinned to the one the
  calling credential is bound to. Authenticated with the session cookie, ordered
  by project id, and paged with `limit` and `page_token`.

- [#1152](https://github.com/zitadel/nextgen/pull/1152) [`ffa4ace`](https://github.com/zitadel/nextgen/commit/ffa4ace5fcd3ba4613f536ad8e169fc8dd45dd46) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Operators can run `nextgen migrate` to apply schema changes and exit without starting the HTTP server. `server` no longer migrates on start unless you pass `--migrate`; `zitadel start` and the published image still migrate.

- [#1145](https://github.com/zitadel/nextgen/pull/1145) [`8fc4472`](https://github.com/zitadel/nextgen/commit/8fc44720d0b93f6d5450bff85cb8ed984712156a) Thanks [@wim07101993](https://github.com/wim07101993)! - Configuration values that differ per environment can now be stored as variables, and managed over the API.

  A variable belongs to a project, and optionally to one of its environments. A configuration document references one as `${{ NAME }}`, and the value entered at the owner serving the request is substituted in. A reference that is the whole field keeps the value's type, so `"${{ RETRY_COUNT }}"` resolves to `10` rather than `"10"`; a reference inside a longer string is rendered into it, so `"https://${{ HOST }}/callback"` resolves to a URL; and a reference nothing was entered for is left as it stands. A variable marked secret is encrypted with the project's own key and stays readable after that key is rotated.

  The project level and each environment are separate owners, not a hierarchy: a variable is read, written and deleted at exactly the owner addressed, and nothing is inherited in either direction. A value that has to hold in several environments is entered in each of them.

  Four endpoints, all scoped to a project by the usual `project_id` and addressing one of its environments with an optional `environment_name`:
  - `GET /variables` returns the variables entered at that owner, keyed by name.
  - `PATCH /variables` enters, replaces and removes variables there. Names absent from the body are untouched, so a partial body is a partial update rather than a truncation, and the body is applied whole or not at all.
  - `GET /variables/{variable_name}` reads one name at that owner.
  - `DELETE /variables/{variable_name}` removes what that owner entered.

  Because owners do not inherit, a name one owner holds reads as `var.not_found` from another, and deleting it there leaves the original standing.

  An `environment_name` has to name an environment the project actually has. Writing to one that does not exist answers `env.not_found` rather than storing a variable at an owner nothing would ever read from. With no inheritance to fall back on, a typo would otherwise read as empty instead of as the project's value. Deleting an environment removes the variables entered on it; the project's own are untouched.

  A variable is written as a bare scalar — `{"RETRY_COUNT": 10}` — or, to state secrecy, as `{"GITHUB_CLIENT_SECRET": {"value": "s3cr3t", "secret": true}}`. The shorthand always means "not a secret", so a value can never become secret by accident, and marking one always leaves a trace in the request.

  A name whose value is `null` is removed from that owner, following RFC 7386 (JSON Merge Patch). One request can therefore enter, replace and remove any number of names together, which is how several variables are removed at once.

  **Secrets are write-only.** A read reports that a secret is held and nothing more: `{"GITHUB_CLIENT_SECRET": {"secret": true}}`. The value stays usable without being readable — a configuration document referencing `${{ GITHUB_CLIENT_SECRET }}` still resolves against the decrypted value when it is served.

- [#1212](https://github.com/zitadel/nextgen/pull/1212) [`5659de3`](https://github.com/zitadel/nextgen/commit/5659de30836c39f4a5a15fc93af62d882905bc75) Thanks [@wim07101993](https://github.com/wim07101993)! - Project keys are now resolved once and kept in memory, so an authenticated request no longer re-reads its encryption key from the database and re-unwraps it with the master key on every call. Two new settings size the caches: `keys.crypter_lru_cache_size` and `keys.signing_key_lru_cache_size`, both defaulting to 1000 entries. Cached entries are dropped when the cache is full and when the server restarts; which encryption key is currently active is never cached, so a future encryption-key rotation still takes effect immediately.

- [#1129](https://github.com/zitadel/nextgen/pull/1129) [`b70e520`](https://github.com/zitadel/nextgen/commit/b70e52035b433e7c3293c54be43352bb59e78dc2) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be created over the API.

  `POST /releases` bundles a release from revisions that already exist, supplied as `(kind, revision_id)` pairs; the handle each revision declares is read from the revision itself and recorded on the release. Submitting a set that a release already pins returns that release with `200` instead of creating a second one, so re-running a deploy on unchanged configuration is a no-op.

  A release pins at most 50 revisions. The bound counts resources rather than revisions — a release holds one revision of each — so it limits how much a project configures, not how often it changes.

  Every release is recorded in the audit stream as `release.created`, carrying what it pinned.

- [#1130](https://github.com/zitadel/nextgen/pull/1130) [`ce3c67c`](https://github.com/zitadel/nextgen/commit/ce3c67c10b7ef7f20a30335fedb07325b6146cad) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be read back over the API.

  `GET /releases` lists a project's releases newest first, carrying metadata only — the pinned set is omitted. `GET /releases/{release_id}` returns one release with the revisions it pins.

- [#1239](https://github.com/zitadel/nextgen/pull/1239) [`390c184`](https://github.com/zitadel/nextgen/commit/390c184755e78806fa96574347c7ca718abeb2d0) Thanks [@wim07101993](https://github.com/wim07101993)! - Team query and get accept a Console session cookie as the signed-in user, so the team list the claim flow lands on loads without a project secret. Team writes are unchanged and still require one.

- [#1142](https://github.com/zitadel/nextgen/pull/1142) [`dc16c48`](https://github.com/zitadel/nextgen/commit/dc16c4889bd2349fe00cbd9393c83b87e1de4843) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Grant create, get, query, and revoke, plus user query, accept a Console session cookie as the signed-in user.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - A property in a user schema may carry a `$schema` keyword with any URI again. The user meta-schema no longer pins it to the JSON Schema 2020-12 draft URL, which the document already declares at its top level.

### Patch Changes

- [#1256](https://github.com/zitadel/nextgen/pull/1256) [`3a10eb6`](https://github.com/zitadel/nextgen/commit/3a10eb61dd7e597ccd5b62d8a39453fb7645673e) Thanks [@mridang](https://github.com/mridang)! - The auth-attempt API can now identify a user, so a client that renders no login step can sign one in. `POST /auth_attempts/{id}/challenges/{id}/verify` resolved an identifier proof against an attribute with an empty name, which matched nobody, so every proof was rejected. It now resolves the login name against the identifier each user schema designates (`x-identifier`), among that schema's users and uniquely registered values only, and it must identify exactly one user — none, or users of more than one schema, rejects the proof. The request is unchanged; the caller never names the property. The completed-factor payloads in an attempt response now also declare the `method` they are discriminated on, pinned per variant, which the server always sent but the schema forbade.

- [#1242](https://github.com/zitadel/nextgen/pull/1242) [`4b8f447`](https://github.com/zitadel/nextgen/commit/4b8f447e5feefbdecd30abcd910b5dabbd14c442) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The permission store gains an index keyed by who holds a grant, so looking up
  everything one person or team can access stays fast as the number of projects
  grows.

- [#1117](https://github.com/zitadel/nextgen/pull/1117) [`7878e5b`](https://github.com/zitadel/nextgen/commit/7878e5bd3e118c6ac2bc128ea4c99e990fdc3398) Thanks [@adlerhurst](https://github.com/adlerhurst)! - A caller who reaches a project through a team grant whose members live in another project now gets HTTP 403 when they lack the specific permission, instead of 404 as if the project did not exist.

- [#1206](https://github.com/zitadel/nextgen/pull/1206) [`fc1bb82`](https://github.com/zitadel/nextgen/commit/fc1bb8299cd1dddde0b5490d74385576b83e4ad4) Thanks [@bastionstack](https://github.com/bastionstack)! - The login widget paints the appearance a branding revision publishes.

  An element `theme` now selects among the sides a revision publishes, and cannot reach one it did not: with a single published side the property has no effect. An embedder pinning `theme="light"` against a dark-only revision gets the dark side.

  Each theme side keeps its own colours: a light key no longer leaks into the dark surface, and the mark comes from the resolved side, so a wordmark drawn for a light card is never placed on a dark one. A revision that publishes one side renders that side only — `auto`, the visitor's operating system, and the element's `theme` property can all ask for the other one, and it is not there to give.

  `shape.radius` accepts the pixel value the contract allows, and scales the whole corner ramp in proportion rather than only the three middle steps, so `none` now squares off checkboxes and fields too. `shape.logo_scale` multiplies the logo height caps. `typography.scale` reaches the text sizes and their leading, so the multiplier changes what the surface renders at.

  `Branding` and its member types are now the wire shapes rather than a parallel client declaration. `BrandingAssets` is removed from the package's exported types, along with the `assets` block it described: `logo_dark`, `favicon` and `background_image` were only ever validated, never rendered. A per-side `theme.light.logo_url` / `theme.dark.logo_url` replaces the first, and the other two have no successor. The client-only `typography.font_family_heading` and `font_family_mono` go the same way — a revision carries one face, and a page with a licensed display face points `--zl-font-family-heading` at it directly.

- [#1183](https://github.com/zitadel/nextgen/pull/1183) [`453f311`](https://github.com/zitadel/nextgen/commit/453f311254d997231dbf94bd344adf3b09d8ef64) Thanks [@bastionstack](https://github.com/bastionstack)! - Say what a claimed project means, and what to do when an app session blocks the claim.

  The claim success screen offered two competing next steps; it now offers one, and states the outcome rather than the mechanics: your project is permanent, open the console. The claim-window badge disappears once the project is claimed, where a countdown no longer means anything.

  A developer who follows the CLI's own journey signs into the scaffolded app first, and that session then blocks the claim on the same address. The screen that follows named the deployment's missing platform project, which is not something they can act on; it now says the session belongs to another project and to sign out of the app and reopen the claim link.

  The console's theme switcher is icon-only, so its options carry tooltips — a monitor glyph reads as "display", not "follow the operating system".

- [#1212](https://github.com/zitadel/nextgen/pull/1212) [`5659de3`](https://github.com/zitadel/nextgen/commit/5659de30836c39f4a5a15fc93af62d882905bc75) Thanks [@wim07101993](https://github.com/wim07101993)! - Claiming a project no longer ends on "Already claimed" after it has just succeeded. The claim page could spend the same claim link twice, and the second attempt — which the server refuses, because a claim link is single use — replaced the confirmation with a message saying another team owns the project. The claim itself was always recorded correctly; only the screen was wrong.

- [#1172](https://github.com/zitadel/nextgen/pull/1172) [`e719e85`](https://github.com/zitadel/nextgen/commit/e719e856e16f573ca74771195c3cf9da509e448a) Thanks [@bastionstack](https://github.com/bastionstack)! - Console loading, error and not-found states are centred in the content area instead of sitting in its top left corner.

- [#1251](https://github.com/zitadel/nextgen/pull/1251) [`5e871b0`](https://github.com/zitadel/nextgen/commit/5e871b0194ac8882e61d2708cc32fcf3f773a7fb) Thanks [@peintnermax](https://github.com/peintnermax)! - The Console's top-left project pill and its Projects page now show the projects you can act on, including ones somebody else granted you access to. Both used to ask for the one project the calling credential is bound to, which on the embedded Console left the pill loading forever. With no projects, the pill says so.

- [#1277](https://github.com/zitadel/nextgen/pull/1277) [`85db700`](https://github.com/zitadel/nextgen/commit/85db70036625cdf6dc4560487c4f7cf6f6694a1d) Thanks [@peintnermax](https://github.com/peintnermax)! - The login widget's text fields no longer stop on the "Clear" cross when tabbing between inputs. The cross remains a pointer-only affordance; Tab now moves from one input straight to the next.

- [#1208](https://github.com/zitadel/nextgen/pull/1208) [`b97a8d1`](https://github.com/zitadel/nextgen/commit/b97a8d1240876e05aba8d34e87af6fd04695cc45) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Fetching a schema from a URL (`POST /schemas` with `kind: schema-url`) is now
  guarded against server-side request forgery and resource exhaustion. By
  default the server refuses to fetch from localhost, private networks, and
  cloud metadata addresses (checked on the resolved IP at connect time, so DNS
  tricks and redirects cannot bypass it), caps responses at 1 MiB, follows at
  most 5 redirects, refuses https-to-http downgrades, and bounds each request
  to 10s with 30s for a whole schema including its `$ref` chain. Rejections
  return distinct errors naming the failing URL. Tune or relax this under the
  new `httpclient` config block; for local development against a loopback
  schema host, set `httpclient.allow_list: [localhost, 127.0.0.0/8, "::1/128"]`.

- [#1212](https://github.com/zitadel/nextgen/pull/1212) [`5659de3`](https://github.com/zitadel/nextgen/commit/5659de30836c39f4a5a15fc93af62d882905bc75) Thanks [@wim07101993](https://github.com/wim07101993)! - The key caches now report to whichever metric exporter `instrumentation.metric` is configured with: `zitadel.cache.lookups` (split into hits and misses), `zitadel.cache.evictions`, and `zitadel.cache.entries`. Each carries a `cache` attribute naming the cache it came from, so the crypter and signing key caches read separately.

- [#1225](https://github.com/zitadel/nextgen/pull/1225) [`b0e0f02`](https://github.com/zitadel/nextgen/commit/b0e0f02ee5c3ad022695a04c8da36ef891289c0b) Thanks [@mridang](https://github.com/mridang)! - `zitadel start` now boots the local server with the platform project and a local admin, so you exist on your own server without signing up, and prints a one-time link that signs you in to the console. The new `zitadel console` command mints a fresh link whenever you need one; the console honours such a link only when it is served from loopback. A local `zitadel setup` attaches the new project to the admin's team, so `zitadel claim` reports it as already owned. Booting the platform project also makes it the server's default project, so the console and the hosted login now point at `proj_platform` rather than at the first project you create; users seeded into another project cannot sign in to them. A harness that wants a bare single-project server sets `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=false` and gets neither the platform project nor the admin — including one built on `@zitadel/testing`, whose `withZitadel` boots the server by running `zitadel start` and so inherits the new default. Users imported with `--user-file` now register unique attributes from their user schema's `x-unique` annotations, so a user whose schema identifies users by email can sign in.

- [#1278](https://github.com/zitadel/nextgen/pull/1278) [`58c25fd`](https://github.com/zitadel/nextgen/commit/58c25fd9dd9776ab3d92a86515c879d6f4888de4) Thanks [@peintnermax](https://github.com/peintnermax)! - The console claim page reads the session once per document and no longer completes the claim on a navigation the router sees while the sign-in widget is up, so a claim link is spent exactly once and the developer sees "Project claimed" rather than "Already claimed" for their own claim.

  `<zitadel-login>` no longer calls `history.back()` to retire its back-gesture sentinel on a terminal step that navigates to `post-sign-in-url`. The traversal fired `popstate` in the host page, and a host router that reloads its route on `popstate` could see the session the handoff exchange had just created and act on it in the document about to be replaced — the console claim page spent its single-use challenge twice that way, once before the navigation and once after, and told the developer their project was already claimed. The sentinel is now retired in place with `history.replaceState`, so the host sees no navigation until the real one.

- [#1161](https://github.com/zitadel/nextgen/pull/1161) [`ae8035f`](https://github.com/zitadel/nextgen/commit/ae8035f23c3eddb056122bb3262131c4ba9f7433) Thanks [@muhlemmer](https://github.com/muhlemmer)! - The server no longer mistakes projected-volume metadata for a master key. Keys discovered in the master key directory are identified by file name, and the scan skipped only directories — but a Kubernetes-style projected secret volume (the shape Cloud Run and GKE mount secrets with) also contains `..data`, a _symlink_ to a timestamped directory. Symlinks are not directories, so `..data` was adopted as a key named `..data` and startup failed with `failed to read encryption key file ".../..data": is a directory`.

  Dot-prefixed entries are now skipped, and the scan follows symlinks so a linked directory is skipped like a real one and the modification time that picks the newest key is the key's rather than the link's. A stray `.DS_Store` or editor swap file no longer becomes the deployment's master key either.

## 1.0.0-alpha.22

### Minor Changes

- [#1169](https://github.com/zitadel/nextgen/pull/1169) [`c7c737a`](https://github.com/zitadel/nextgen/commit/c7c737a32dd62368161db2ab90d93af800c07198) Thanks [@bastionstack](https://github.com/bastionstack)! - Land the claim page on sign-up with a claim-window countdown, drop passkeys from the shipped default login flow, and fix three sign-in surface defects found in design QA.

  A developer opening a claim link from `zitadel claim` normally has no account on the deployment yet, so the claim page now enters the flow with `purpose="register"`; the register step's own `sign_in` action carries the returning developer back. Beside every state of that page it shows how long the project can still be claimed, read from the new unauthenticated `GET /projects/{project_id}/claim/window?challenge_id=...`, so an expired claim _link_ no longer reads as an expired _project_. The sign-in widget grows an `attribution-trailing` slot for it: the design has always drawn a badge beside the "Secured with Zitadel" trustmark, and the widget could not fill it because nothing on a flow response carries a duration — a host that has one can now put it there, and an embed that ignores the slot renders exactly as before.

  The shipped `password-first` login flow no longer offers `passkey` on `identifier`/`password` or `passkey_register` on `register` — the passkey legs proved unreliable in testing, and the `passkey-first` preset remains the way to offer them.

  Three fixes to the sign-in surface itself: the alert's error icon keeps its 16px size and centres on the first line of text instead of shrinking under a long message and floating above a short one; a terminal step that is about to navigate no longer paints a "you are signed in" screen the host immediately replaces, so one sign-in produces one confirmation; and the sign-up card gains the subtitle every other step already had.

- [#1093](https://github.com/zitadel/nextgen/pull/1093) [`82186ce`](https://github.com/zitadel/nextgen/commit/82186ce7da8dd96cd0f178a3a7c9994d7ee00cea) Thanks [@grvijayan](https://github.com/grvijayan)! - Flow definitions are revisioned: `POST /flow_definitions` publishes a new
  revision on every call, so a repeated `name` no longer returns 409, and
  `GET /flow_definitions` accepts a `name` filter that lists one flow's
  revisions newest first.

- [#1118](https://github.com/zitadel/nextgen/pull/1118) [`c3fbdee`](https://github.com/zitadel/nextgen/commit/c3fbdee479ed94ab6cf511ec8441db68bd9821b5) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add POST /grants/query to list a project's collaboration grants, with always-on user-ref or team-ref labels and an opt-in `expand: ["principal"]` that embeds the GET user or GET team body.

- [#1155](https://github.com/zitadel/nextgen/pull/1155) [`af21963`](https://github.com/zitadel/nextgen/commit/af21963a99d6f827699249fa524fbc64f2e6baab) Thanks [@vitorbari](https://github.com/vitorbari)! - The events API defines the `release.created` event type and its payload.

  The payload carries the release's `content_hash`, its audit metadata (`message`, `git_sha`, `git_dirty`) and the `(kind, handle, revision_id)` tuples the release pins, so an audit stream answers what a release changed without reading the releases table. Nothing emits the event until `POST /releases` is implemented.

- [#1115](https://github.com/zitadel/nextgen/pull/1115) [`472a182`](https://github.com/zitadel/nextgen/commit/472a18216b472cdcd76620b1f11f37ce997fcdcb) Thanks [@vitorbari](https://github.com/vitorbari)! - Adds persistence support for **releases** — immutable, project-scoped configuration snapshots that pin one revision of each resource they include.

  Release records store their pinned revisions and assembly metadata. A project-scoped content-hash index prevents duplicate snapshots and provides the storage contract needed for idempotent release orchestration in a follow-up.

- [#1146](https://github.com/zitadel/nextgen/pull/1146) [`e04e3ce`](https://github.com/zitadel/nextgen/commit/e04e3ceba65ac35329c2cde99f9fea1b1530ef32) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Unclaimed projects can now only be claimed within 14 days of creation. After that, claim init and complete return 410 `proj.claim_window_expired` (distinct from the retryable `proj.claim_expired` challenge error), and claim status reports the same final 410 for a pending challenge, taking precedence over challenge expiry so polling clients stop suggesting a futile retry. The claim grant is the status route's source of truth: a project claimed through another concurrent challenge reports `completed` with its owning team, never a false expiry verdict. Nothing is deleted when the window closes.

  Separately, default-project resolution (the console runtime document and the bare hosted login) now skips the built-in platform project in its first-created heuristic: a deployment that once ran with `platform.bootstrap_project` and later disabled it resolves its first real project instead of the leftover platform row. Explicit `platform.project_id` configuration is unchanged.

### Patch Changes

- [#1134](https://github.com/zitadel/nextgen/pull/1134) [`c0bef04`](https://github.com/zitadel/nextgen/commit/c0bef048c305cd4fdac5d44bd1219a3fc08e550a) Thanks [@muhlemmer](https://github.com/muhlemmer)! - createProject response now includes the project name field.

- [#1150](https://github.com/zitadel/nextgen/pull/1150) [`fce5a75`](https://github.com/zitadel/nextgen/commit/fce5a755fee3dab0d1e013b4ab198755d2dda4c5) Thanks [@vitorbari](https://github.com/vitorbari)! - Fix three sign-in dead ends. Choosing "sign in with a passkey" on a password
  step no longer treats the password box the browser posts alongside it as a
  submission, so the WebAuthn prompt appears instead of a required-field or
  invalid-credentials error. Going back to the identifier step now releases the
  user resolved by the abandoned attempt, so re-entering an address signs in
  normally instead of failing with "The user was already authenticated". And
  signing up with an address that already has an account now completes: that
  sign-in reached the final step without a handoff token, leaving the user
  unable to exchange it for a session.

- [#1136](https://github.com/zitadel/nextgen/pull/1136) [`1f5e7b9`](https://github.com/zitadel/nextgen/commit/1f5e7b9d8ccd1282a81f8541f359376ddd0947bc) Thanks [@muhlemmer](https://github.com/muhlemmer)! - Flow submit endpoint now rejects requests with unrecognized top-level properties instead of silently ignoring them.

- [#1135](https://github.com/zitadel/nextgen/pull/1135) [`4a637a3`](https://github.com/zitadel/nextgen/commit/4a637a3fed02f969cae61a427d293ca226bd6a4a) Thanks [@muhlemmer](https://github.com/muhlemmer)! - instrumentation.log.level, instrumentation.log.format, and instrumentation.log.streams now accept string names (e.g. debug, json, request) in addition to numeric values.

## 1.0.0-alpha.21

### Minor Changes

- [#1124](https://github.com/zitadel/nextgen/pull/1124) [`6b59d5a`](https://github.com/zitadel/nextgen/commit/6b59d5a37d731abad0ef05b2699da2a0d860ed89) Thanks [@bastionstack](https://github.com/bastionstack)! - Show each user's teams in the console users list. The memberships ride along on
  `POST /users/query` with `expand: ["teams"]`, so the column costs no request per
  row, and a user on more teams than the embedded list carries says so rather than
  presenting the cap as the whole roster. A credential that may not read
  memberships keeps the list and loses the column.

- [#1085](https://github.com/zitadel/nextgen/pull/1085) [`a59b288`](https://github.com/zitadel/nextgen/commit/a59b288e4e52a3274c1ab4b5e4c241f1083aac6b) Thanks [@livio-a](https://github.com/livio-a)! - Session responses identify their user through a resolved **user ref** derived
  from the user schema's own `x-identifier`/`x-display` designations (ADR 058),
  replacing the convention-resolved flat `name`/`email` fields this supersedes
  (see the earlier `GET /sessions/me` identity changeset). Rendering follows one
  chain everywhere: `display`, falling back to `identifier`, then `user_id`.
  - `@zitadel/server`: `GET /sessions/me`, session get, and query sessions embed
    `user` (`{user_id, identifier, identifier_property, display}`), the list
    path hydrated with one batch resolution per page — listed sessions now carry
    user identity at all. The conventional attribute-name resolver
    (`name`/`givenName`+`familyName`/`email`) is removed.
  - `@zitadel/api`: the regenerated client types the new `user` ref component.
  - `@zitadel/components`: `<zitadel-session>`/`<zitadel-logout>` render from
    the ref; the `zitadel-signout` detail is now `{display, identifier}`;
    logout templates substitute `{{display}}`/`{{identifier}}` (the old
    `{{name}}`/`{{email}}` tokens keep filling as aliases).
  - `@zitadel/sdk-core` (and every SPA SDK via the shared contract):
    `NextgenSession`/`ClientSession` become `{userId, identifier,
identifierProperty, display}`; JWT-claim identities map `name` → `display`
    and `email` → `identifier`.
  - `@zitadel/sdk-next` / `@zitadel/sdk-nuxt`: server and client session reads
    return the new shape.
  - `@zitadel/cli`: scaffolded Nuxt auth plugins emit the new fields.

  **Breaking:** the flat `name`/`email` session fields and the old SDK session
  shape are gone. An unknown property is dropped rather than rejected, so a
  client left on the old fields reads silently empty values instead of failing
  loudly — update server, SDKs, and app chrome together.

- [#1092](https://github.com/zitadel/nextgen/pull/1092) [`7a06425`](https://github.com/zitadel/nextgen/commit/7a06425a1b30a448bf05da8d870bd4570d304060) Thanks [@livio-a](https://github.com/livio-a)! - User responses carry the derived identity of ADR 058 §3a: the envelope
  gains read-only `identifier`, `identifier_property`, and `display`,
  resolved live from each user's own schema designations
  (`x-identifier`/`x-display`) on every read path — query users (one batch
  resolution per page), get by id, `users/me`, and the create read-back.
  Clients render `display`, falling back to `identifier`, then `id`, with
  zero designation logic of their own. The embedded console (shipped inside
  `@zitadel/server`) renders them: the users list gains a leading **User**
  identity column on exactly that chain plus a dedicated role-named
  **Identifier** column (platform-derived, outside the schema-driven column
  set), the user detail heads with the identity, and the console's
  convention-based display-name guesser is removed.

### Patch Changes

- [#1126](https://github.com/zitadel/nextgen/pull/1126) [`21beee0`](https://github.com/zitadel/nextgen/commit/21beee0fe6d6b7df07a05f2bf9b8570bc72d4127) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The server now mints claim and dashboard URLs from a dedicated `server.public_base` setting (env `NEXTGEN_SERVER_PUBLIC_BASE`, default `https://nextgen.zitadel.cloud`) instead of deriving them from the schema identity namespace. Deployments reachable at another origin — a local server most of all — set the new key and `zitadel claim` opens the right console instead of a dead `nextgen.com` address. A misconfigured base (query, fragment, userinfo, or a non-http(s) scheme) now fails at startup instead of leaking into every minted URL.

- [#1090](https://github.com/zitadel/nextgen/pull/1090) [`941645e`](https://github.com/zitadel/nextgen/commit/941645e194c9d2b0d1f0aa484f0c0d518bddafc8) Thanks [@livio-a](https://github.com/livio-a)! - Internal plumbing for ADR 058 §3/§4: the `user-ref` resolution primitives
  (designation readers, `domain.ResolveUserRef`, and the batched
  `(project_id, user_ids) → refs` resolution port) and the inert `user-ref`
  wire component. No endpoint behavior changes yet — session adoption ships
  separately.

## 1.0.0-alpha.20

### Major Changes

- [#982](https://github.com/zitadel/nextgen/pull/982) [`c1ee831`](https://github.com/zitadel/nextgen/commit/c1ee83117f22e50885bf551740ba5719832c0bc9) Thanks [@vitorbari](https://github.com/vitorbari)! - Remove `GET /users`. `POST /users/query` replaces it, matching projects and
  teams, which have no `GET` collection either. Callers move from
  `listUsers({ limit, page_token })` to `queryUsers({ limit, page_token })`,
  which additionally accepts `filter` and `sorting`.

### Minor Changes

- [#981](https://github.com/zitadel/nextgen/pull/981) [`c8dfb1f`](https://github.com/zitadel/nextgen/commit/c8dfb1f3d64d10c9535184994a6221a5a159d103) Thanks [@vitorbari](https://github.com/vitorbari)! - Add `POST /users/query`, the structured-filter user list. Filter and sort by
  `created_at`, `id`, `schema`, `status`, or `lifecycle_owner_team_id`, paginated
  with the same cursor contract as the other query endpoints. Unlike them it
  takes no `project_id` — the users list is bound to the token's own project.

- [#1070](https://github.com/zitadel/nextgen/pull/1070) [`cb6894d`](https://github.com/zitadel/nextgen/commit/cb6894dc8763758a785c775d5fa7c6fa80d1181d) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `POST /projects/{project_id}/claim/complete` now distinguishes two reasons for its 403. `claim.no_personal_team` still means the user holds no team membership at all, which clears itself because the next sign-in provisions one. The new `claim.personal_team_not_active` means the membership exists but is not active, so provisioning will not clear it, and `details.details.membership_status` says which state it is in: `removed` (withdrawn by deactivating the team or the user, so someone has to restore the user's access — the team itself may still be active), `inactive` (suspended), or `pending` (an unaccepted invitation). Clients can branch on the code to stop offering one message for both, and on the status to say what would actually clear it. The 403 response is now a `oneOf` over the two codes discriminated on `code`, so generated clients get a variant per code instead of typing every 403 as the old one.

- [#1078](https://github.com/zitadel/nextgen/pull/1078) [`bb8b010`](https://github.com/zitadel/nextgen/commit/bb8b0102145ee9ed75fc3e334185478a656ed4f1) Thanks [@peintnermax](https://github.com/peintnermax)! - The console serves the project claim page at `/claim`: a developer opening a claim link authenticates through the platform login widget and the project is attached to their personal team, with explicit outcomes for an expired, already-claimed, or unauthorized challenge instead of a redirect loop.

- [#1075](https://github.com/zitadel/nextgen/pull/1075) [`309ae57`](https://github.com/zitadel/nextgen/commit/309ae57e20145b6417d77726624e7ceb6c1a288b) Thanks [@wim07101993](https://github.com/wim07101993)! - Projects now carry **environments** — the runtime slots a release is deployed onto (ADR 035). Two read endpoints ship: `GET /environments` lists a project's environments by name, and `GET /environments/{name}` reads one by its project-unique name, which is the handle a deploy target is already known by.

  Environments are identity only for now: `{ id, project_id, name, created_at }`, with no link to a release yet. Because there is no create endpoint, every project — new or created through the CLI — is seeded with `dev`, `staging` and `prod` at creation, and the set cannot be changed until environment lifecycle lands. Existing projects are not backfilled.

  Seeding emits one `environment.created` audit event per environment.

- [#1071](https://github.com/zitadel/nextgen/pull/1071) [`b1a4899`](https://github.com/zitadel/nextgen/commit/b1a489967af31962f4eba834f64f9825f4e525e3) Thanks [@vitorbari](https://github.com/vitorbari)! - `POST /users/query` accepts `expand: ["lifecycle_owner_team"]`, which resolves
  each user's `metadata.lifecycle_owner_team_id` into the team itself at
  `metadata.lifecycle_owner_team`. It is the same body `GET /teams/{team_id}`
  serves, so a list of users renders its owning teams without a request per user.

  The property is absent when not requested and `null` when the user is
  self-owned. Expanding it requires `team.read` in addition to `user.read`; the
  id alone stays unconditional.

- [#984](https://github.com/zitadel/nextgen/pull/984) [`b2a74e4`](https://github.com/zitadel/nextgen/commit/b2a74e49eb44448c4c2203ce5642698c45ef8863) Thanks [@vitorbari](https://github.com/vitorbari)! - Embed a user's team memberships on `POST /users/query` with
  `expand: ["teams"]`, saving a request per user. The property is omitted when
  not requested and `[]` when the user has none. Embedded lists are capped at 10
  with `teams_truncated`; the whole list stays at `GET /users/{user_id}/teams`.

- [#983](https://github.com/zitadel/nextgen/pull/983) [`25c1802`](https://github.com/zitadel/nextgen/commit/25c1802a9df257d7eca1a2469cb4caf389118a25) Thanks [@vitorbari](https://github.com/vitorbari)! - Filter users by team: `POST /users/query` accepts a `team_id` filter field,
  restricting the result to users holding an active membership in that team.
  `equals` only, and it may be given once. It is filterable but not sortable.

  As everywhere on the user endpoints, `team_id` is membership, not lifecycle
  ownership — `lifecycle_owner_team_id` is a separate filter field answering a
  different question: which team may deprovision the user.

- [#1079](https://github.com/zitadel/nextgen/pull/1079) [`7910305`](https://github.com/zitadel/nextgen/commit/79103051d4fa05897fa63f4e4a87dcdfd0b0b37f) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `GET /flow-definitions` accepts `expand=user_schema` and embeds each flow definition's user schema on the entry, the same object `GET /schemas/{id}` returns, so a directory shows schema names from one request instead of one schema request per flow. The property is omitted when not requested and `null` when the referenced schema cannot be resolved or read; an unknown expand value is rejected with a 400. Expansion changes neither ordering nor page tokens.

- [#986](https://github.com/zitadel/nextgen/pull/986) [`b1bcc37`](https://github.com/zitadel/nextgen/commit/b1bcc3740fe780297761baaf69f9df403927efcc) Thanks [@grvijayan](https://github.com/grvijayan)! - `GET /flow_definitions` now returns each row as the same `{id, project_id, flow_definition, created_at, updated_at}` representation that `GET /flow_definitions/{id}` returns, so a list row carries the flow's name, status, user schema, purposes and steps. The flat summary it returned before is gone, and with it the `schema_uri` field, which the response declared but the server never populated. Clients that read `name` or `status` from the top level of a list row must read them from `flow_definition`.

  `POST /flow_definitions` and `PUT /flow_definitions/{id}` now return the `created_at` and `updated_at` the database wrote. Both answered with zero timestamps before.

- [#988](https://github.com/zitadel/nextgen/pull/988) [`0a9a5af`](https://github.com/zitadel/nextgen/commit/0a9a5afd0336382ca8ebef9c646f09acde2d7ada) Thanks [@livio-a](https://github.com/livio-a)! - Login flows resolve the identifier from the schema's designation: a flow field carries the identifier challenge only when it names the schema-root `x-identifier` property. Other unique properties keep their uniqueness for storage but are no longer treated as login identifiers.

- [#1004](https://github.com/zitadel/nextgen/pull/1004) [`b94e797`](https://github.com/zitadel/nextgen/commit/b94e79767e84e1898f6ffe0f97e9c629a3788f86) Thanks [@vitorbari](https://github.com/vitorbari)! - Reading a user's team memberships now requires `team_membership.read` on top of
  `user.read`, on every surface that serves them: `GET /users/{user_id}/teams`,
  and `POST /users/query` when `expand` asks for `teams` or a filter selects on
  `team_id`. Requesting any of them without it answers `403` rather than quietly
  omitting the data or serving the filtered page.

  Granular scopes are not minted yet, so an operator project secret satisfies the
  requirement for now; browser-plane preview secrets do not.

- [#1026](https://github.com/zitadel/nextgen/pull/1026) [`3474d05`](https://github.com/zitadel/nextgen/commit/3474d05856a796cd1bb8b9b20ac1d49312b5c149) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add grant create, get, and revoke APIs for project viewer/editor/admin bindings.

- [#913](https://github.com/zitadel/nextgen/pull/913) [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b) Thanks [@bastionstack](https://github.com/bastionstack)! - feat: the sign-in and sign-up surface is rebuilt on the shadcn design language. The card, fields, buttons, alert and trustmark are re-cut to the shadcn geometry and re-keyed onto the shadcn token roles, so every colour now comes from a semantic `--zl-*` role and light mode falls out of the token layer. Form-level alerts move below the fields, forgot-password moves onto the password field's label row, and headings and labels are set in the display face. Tenant branding, the `part`/`exportparts` hooks and `suppress-header` are unchanged.

- [#951](https://github.com/zitadel/nextgen/pull/951) [`0fa2e45`](https://github.com/zitadel/nextgen/commit/0fa2e45fe265e0f90c68c664c3c460cbc85781ea) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Passkeys can now be registered through the management API: `POST
/users/{user_id}/passkeys` (scope `user.write`) starts a WebAuthn ceremony and
  returns the creation options, and `POST
/users/{user_id}/passkeys/{registration_id}` verifies the attestation and
  stores the credential with an optional display name. Combined with `POST
/users` and `PUT /users/{user_id}/password`, backends can provision users with
  either credential type without going through the hosted login flow.

- [#979](https://github.com/zitadel/nextgen/pull/979) [`3017d95`](https://github.com/zitadel/nextgen/commit/3017d95238f8d7bf05b4f0426c57c83b33872e7a) Thanks [@peintnermax](https://github.com/peintnermax)! - Deployments that opt into the platform plane via `platform.bootstrap_project` provision their users a personal team: every session exchange ensures the team and its membership, so a freshly registered developer can complete a project claim without manual seeding, and users created before this change converge on their next sign-in. Provisioning is best-effort and never fails the sign-in, so a session can briefly exist before its team does; `claim/complete` answers `claim.no_personal_team` until the next exchange, which retries. Standalone deployments that merely pin `platform.project_id` are unaffected.

  `platform.bootstrap_project` now seeds a usable project rather than a bare row: encryption and signing keys, the default user schema, and the default login flow definitions are created with it, so a bootstrapped platform project can serve the registration and sign-in the platform plane exists for.

  **Upgrade note for existing `platform.bootstrap_project` deployments.** The previous bootstrap created the platform project as a bare row with none of that, and there is no way to seed one in place yet. The server therefore refuses to start when it finds a platform project without an active token encryption key, rather than booting into a project that cannot serve a registration. If you hit this, unset `platform.bootstrap_project` **and** set `platform.project_id` to `proj_platform`, which starts with the pre-upgrade behaviour; track in-place seeding under [#527](https://github.com/zitadel/nextgen/issues/527). Set both, not just the flag: with neither set, the default project falls back to the earliest-created one, which silently repoints console and claim routing away from the platform project unless it happened to be created first. Do not delete the platform project to force a reseed: deletion cascades to its users, teams, schemas, sessions, and grants.

- [#1088](https://github.com/zitadel/nextgen/pull/1088) [`79ea448`](https://github.com/zitadel/nextgen/commit/79ea4487b59f293f6306528c9199a6c57837f5cc) Thanks [@vitorbari](https://github.com/vitorbari)! - The API contract gains **releases** — immutable, project-scoped configuration snapshots. A release pins one revision of each resource it includes and records who assembled it, from what commit, and why; it carries pointers and metadata, never resource content.

  Three endpoints are described: `POST /releases` bundles a release from revision ids that already exist, `GET /releases` lists a project's releases newest first with the pinned set omitted, and `GET /releases/{release_id}` reads one release with its pointers.

  `POST /releases` is idempotent on the pinned set — metadata is excluded from the comparison, so re-submitting the same revisions with a different message answers `200` with the release that already pins them instead of `201` and a duplicate.

  This ships the contract and the generated clients only. The endpoints answer `501` until the implementation lands.

- [#964](https://github.com/zitadel/nextgen/pull/964) [`d7aefb3`](https://github.com/zitadel/nextgen/commit/d7aefb3020cf7fb32cfc89229fb379c320ad5898) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Record observed requestor IP, User-Agent, and Origin on Path A `request.api` event metadata so SIEM pipelines can join mutations via `request_id`.

- [#987](https://github.com/zitadel/nextgen/pull/987) [`4a8d546`](https://github.com/zitadel/nextgen/commit/4a8d546d8abd6902f2e19c50e8b980f91451bbfd) Thanks [@livio-a](https://github.com/livio-a)! - User schemas can now declare their identity: the schema-root `x-identifier` keyword names the leaf property whose value identifies a user, and `x-display` lists the property paths that render the display name. Inline schema uploads validate the designations — every designated property must exist and declare a scalar type, the identifier must additionally be unique within the project, and a schema that enables password authentication must designate an identifier, since password verification is unreachable without one. The shipped default human-user schema designates `email`.

- [#932](https://github.com/zitadel/nextgen/pull/932) [`2bd640d`](https://github.com/zitadel/nextgen/commit/2bd640d920f4c30eb711a101640da9563e6cef6f) Thanks [@vitorbari](https://github.com/vitorbari)! - `GET /schemas` accepts a `kind` query parameter, so you can list only the user schemas in a project instead of every schema document it has stored. The console's User schemas screen now uses it.

  The `schema.created` audit event carries the schema's kind and object type, where it previously carried an empty payload.

- [#930](https://github.com/zitadel/nextgen/pull/930) [`1ef3c32`](https://github.com/zitadel/nextgen/commit/1ef3c32fd6fa7091f2300fa9e210f43040dbd143) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `GET /schemas` and `GET /schemas/{id}` now return each schema as an `{id, schema, metadata}` envelope carrying the full customer-authored document, and `GET /schemas` wraps its rows in a `{schemas: [...]}` object. The two read endpoints share one representation; the resource `id` and `metadata.created_at` are server-owned and can no longer collide with keys in the document. Clients that read the bare document from `GET /schemas/{id}` or the bare `{id, created_at}` array from `GET /schemas` must unwrap the envelope.

- [#946](https://github.com/zitadel/nextgen/pull/946) [`78915e0`](https://github.com/zitadel/nextgen/commit/78915e0595901fd134ec92f7074ca37cb6a7ddbe) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `GET /schemas` now pages by cursor: it takes `limit` (default 20, max 100) and `page_token`, returns `next_page_token`, rejects malformed or mismatched page tokens with `req.invalid`, and drops the never-implemented `offset` parameter.

- [#957](https://github.com/zitadel/nextgen/pull/957) [`14cc4df`](https://github.com/zitadel/nextgen/commit/14cc4dff9424e0ec8024f1821786b0967930505b) Thanks [@vitorbari](https://github.com/vitorbari)! - `GET /schemas` takes a `revisions` parameter: `all` (the default) keeps returning every revision, and `latest` returns the newest revision of each `objectType` — one row per schema. Schemas stored without an `objectType` are returned by both. A `page_token` is bound to the mode it was issued in and is rejected by the other, and the console's user-schema directory and add-user picker now show one row per schema rather than one per edit.

- [#947](https://github.com/zitadel/nextgen/pull/947) [`19fc783`](https://github.com/zitadel/nextgen/commit/19fc7835e23d04da9c458bda2fda39c4aa9dbc00) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The console's schema directory now pages through `GET /schemas` with a `Load more` button, and `zitadel schemas list` walks every page so the printed revision history stays complete.

- [#976](https://github.com/zitadel/nextgen/pull/976) [`b8b5b97`](https://github.com/zitadel/nextgen/commit/b8b5b970c6cf99d2e60b55737fce860876b16577) Thanks [@muhlemmer](https://github.com/muhlemmer)! - Filter sessions by team on `POST /sessions/query`. The new `lifecycle_owner_team_id` filter field returns the sessions of the users whose lifecycle that team owns — the same users it can deactivate and whose sessions it can revoke. Roster membership does not match: a collaborator on the team's roster whose lifecycle another team (or the user themselves) owns is not returned. A session stays project-scoped and carries no team, so the link is read from the user at query time; a session of a self-owned user, and a session with no user, match no team.

  The change also ships an index-only schema migration: `sessions` gains `(project_id, created_at, id)` and `(project_id, user_id)`, and on SQLite `users` gains the lifecycle-owner index the other dialects already had. It adds no column or table, but it does close a pre-existing gap — before it, every page of `POST /sessions/query` scanned and sorted a project's whole session table (127 ms for an unfiltered first page at 2M sessions, against 0.44 ms after). On PostgreSQL the indexes are built `CONCURRENTLY`, so upgrading does not block session creation or exchange.

- [#950](https://github.com/zitadel/nextgen/pull/950) [`2a0623b`](https://github.com/zitadel/nextgen/commit/2a0623bfc5f045905de8930fe45aeadf3de10f78) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Sessions created by sign-up now record how the user authenticated: registering
  with a passkey yields a session with a verified passkey factor, and registering
  with a password yields one with a verified password factor. Passkey sign-up
  also became atomic — if the chosen identifier is already taken, the flow now
  routes to `user_already_exists` (matching the password path) instead of
  silently attaching the credential, and no partial user is left behind. The
  `pkreg.not_found` error code disappeared from `POST /flow/{id}/submit`; an
  expired or unknown registration ceremony now surfaces as `att.stale_challenge`.

### Patch Changes

- [#912](https://github.com/zitadel/nextgen/pull/912) [`67b3c5a`](https://github.com/zitadel/nextgen/commit/67b3c5a354c49fa066c96d1ce93421e6efadd9df) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Wire the claim init/status/complete endpoints to the claim service (ADR 046): challenge tokens now use the contract's `ch_` wire prefix, the 409 already-claimed response carries flat `details.{team_id, dashboard_url}`, and the API handler resolves the platform-project pin in bootstrap mode so claim/complete accepts platform sessions.

- [#945](https://github.com/zitadel/nextgen/pull/945) [`2f1b2f4`](https://github.com/zitadel/nextgen/commit/2f1b2f4dce2ca5c1c9582e9737ca143d1bc97177) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Completing a project claim as a user without an active personal team now returns a clear 403 with code `claim.no_personal_team` instead of a 500, and owning-team grants can no longer be created with an expiry: project ownership ends only by explicit transfer or revocation, never by lapse.

- [#912](https://github.com/zitadel/nextgen/pull/912) [`67b3c5a`](https://github.com/zitadel/nextgen/commit/67b3c5a354c49fa066c96d1ce93421e6efadd9df) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Derive claim state from the active owning-team grant instead of a denormalized resource-scope team marker (ADR 054): claim/complete writes only the authz_assignments grant, claim status and events visibility read it, and a per-dialect uniqueness guarantee (partial unique index on Postgres/SQLite, NULL_FILTERED owning_team_key index on Spanner) keeps at most one active owning team per project, closing the double-claim race.

- [#931](https://github.com/zitadel/nextgen/pull/931) [`d997952`](https://github.com/zitadel/nextgen/commit/d997952eb28ebb1ea81b3291ef8b632a828f0eb4) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The console renders the schema directory and the add-user schema picker from the single `GET /schemas` response instead of fetching every schema's document individually.

- [#980](https://github.com/zitadel/nextgen/pull/980) [`c8288b5`](https://github.com/zitadel/nextgen/commit/c8288b58d8370fb1e60ad366e394e6c575d9ed49) Thanks [@vitorbari](https://github.com/vitorbari)! - Document what `team_id` does on the user endpoints. On `POST /users` it adds
  the new user to that team and scopes team-unique attributes; on
  `GET /users/{user_id}` it serves the user only when they hold an active
  membership there. Both are membership, not lifecycle ownership — which is
  reported as `metadata.lifecycle_owner_team_id` and cannot be set through the
  API. No request or response shape changed.

- [#1086](https://github.com/zitadel/nextgen/pull/1086) [`3f3dd43`](https://github.com/zitadel/nextgen/commit/3f3dd4312b52b90e3cb96d01826b488f55a1dcab) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Fix embedded default-login-flow seeding dropping each transition's `purpose`
  field, which left the login flow's Sign Up link unable to switch the flow
  into registration mode.

- [#1036](https://github.com/zitadel/nextgen/pull/1036) [`7d27c9c`](https://github.com/zitadel/nextgen/commit/7d27c9cdf26230f02e34b10169df98f958c4dae1) Thanks [@wim07101993](https://github.com/wim07101993)! - `GET /flow_definitions` now bounds its result set. A request that omits `limit` returned every flow definition in the project; it now returns the same default page of 20 as the other list endpoints, capped at 100, and hands back a `next_page_token` to walk the rest.

- [#960](https://github.com/zitadel/nextgen/pull/960) [`ad19e29`](https://github.com/zitadel/nextgen/commit/ad19e29957bd8d4caf146ae87d6e3775e582cd87) Thanks [@livio-a](https://github.com/livio-a)! - Login identifier lookups now match only uniquely-registered attribute values. Previously, an equal value stored under the same key as a non-unique attribute of another user (for example a notification email address) made the lookup ambiguous and rejected the legitimate user's sign-in.

- [#970](https://github.com/zitadel/nextgen/pull/970) [`6098080`](https://github.com/zitadel/nextgen/commit/609808008e5be1159f7eadf3d904de52c9ea3b70) Thanks [@livio-a](https://github.com/livio-a)! - Unique attribute values are now compared case-insensitively (Unicode case folding): `Alice@Example.com` and `alice@example.com` register as one unique value and resolve to the same user at sign-in regardless of typed casing. Stored attribute values keep their original casing.

## 0.1.0-alpha.19

### Minor Changes

- [#807](https://github.com/zitadel/nextgen/pull/807) [`c0b5a68`](https://github.com/zitadel/nextgen/commit/c0b5a6867d457d3cea495293b43584ce47af7f7b) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Gate in-project management APIs through the authz permission resolver (403/404 by foothold) and seed sk_proj grants on CreateProject so the project secret can set up the project.

- [#894](https://github.com/zitadel/nextgen/pull/894) [`46ccc08`](https://github.com/zitadel/nextgen/commit/46ccc080befcd6f1401248f1a891e37c0d1d8626) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Management list endpoints now return a filtered view when the caller has a project foothold but only a team- or resource-scoped grant, instead of HTTP 403.

- [#811](https://github.com/zitadel/nextgen/pull/811) [`982e885`](https://github.com/zitadel/nextgen/commit/982e8853b94a748c420ddf2614206225ae76eb94) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Inject an authz EXISTS list predicate into management list queries after a successful project-level Check. The predicate enforces RSI-backed visibility / TOCTOU for principals that already passed the gate. Team-scoped HTTP list narrowing is not live yet; SQL + stmttest are the substrate for a follow-up ([#834](https://github.com/zitadel/nextgen/issues/834)).

- [#801](https://github.com/zitadel/nextgen/pull/801) [`20ad1fe`](https://github.com/zitadel/nextgen/commit/20ad1fe1fd369688676d939d9eda9adf94ef7330) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add the authz permission resolver library (Check / ListObjects), storage statements, and L4 oracle tests across Postgres, Spanner, and SQLite.

- [#809](https://github.com/zitadel/nextgen/pull/809) [`6904475`](https://github.com/zitadel/nextgen/commit/690447504a4a1a524074103c7d28c4332711c4bd) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Dual-write schema, branding, flow definition, and session creates into resource_scope_index so flat-by-id permission checks can resolve project scope for those path ids.

- [#810](https://github.com/zitadel/nextgen/pull/810) [`a0c8f7a`](https://github.com/zitadel/nextgen/commit/a0c8f7ab8b7646e10a2d1ecc73e2594eb64957cc) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Resolve path-id management API scope from resource_scope_index before the permission check, and drop the required project_id query parameter from by-id operations. The CLI sync/setup path matches that contract and no longer sends project_id on get/update/delete by id.

- [#893](https://github.com/zitadel/nextgen/pull/893) [`a869184`](https://github.com/zitadel/nextgen/commit/a86918457a25755974c24066307724f50dd77077) Thanks [@adlerhurst](https://github.com/adlerhurst)! - A team- or resource-scoped grant can now authorize a by-id management read or write when the resource lives in that team (or is the granted resource). Creating project-wide resources still requires a project-scoped grant.

- [#785](https://github.com/zitadel/nextgen/pull/785) [`215ca5c`](https://github.com/zitadel/nextgen/commit/215ca5c7cb6d179424469308f5aac33d809af3c8) Thanks [@vitorbari](https://github.com/vitorbari)! - Flow steps can now collect nested user-schema properties by their dotted path,
  for example `"fields": ["address.street"]`. The field renders like any other
  scalar input and its value is stored under the same `address.street` attribute
  key the user API already uses, so it reads back as a nested object.

  A nested field is only marked required when every object above it is required
  too, and a required object is satisfied by collecting one of its leaves: a
  schema declaring `required: ["address"]` with `address.required: ["street"]` is
  satisfied by a step collecting `address.street`. Collecting into an _optional_
  object brings its own `required` list into force for the same reason — the
  object exists in the document only because one of its leaves was collected, so
  a step collecting `shipping.city` must collect `shipping.street` too. Naming an
  object- or array-typed property directly is rejected when the flow definition is
  saved instead of failing part way through the flow.

- [#816](https://github.com/zitadel/nextgen/pull/816) [`c4d9c76`](https://github.com/zitadel/nextgen/commit/c4d9c76e5ca0f15b41ffabb6383f4f77187abacd) Thanks [@bastionstack](https://github.com/bastionstack)! - The console now has Projects screens. The directory lists the projects it can see with their creation date, and opening one shows its id and creation date beside the name, where the name can be edited and saved. Projects returns to the sidebar as a designed screen rather than a key/value view reachable only by URL.

- [#914](https://github.com/zitadel/nextgen/pull/914) [`d5ba4d2`](https://github.com/zitadel/nextgen/commit/d5ba4d268a84c57ced65ef8cbb99735c108617de) Thanks [@bastionstack](https://github.com/bastionstack)! - The console's Teams directory can be searched by name and filtered by status. Search matches part of a name, ignoring case, across every team in the project rather than only the page on screen; the `Active` and `Deactivated` tabs narrow the list the same way. Both are kept in the page's address, so a filtered list can be linked, reloaded, and stepped back through.

- [#813](https://github.com/zitadel/nextgen/pull/813) [`659ad19`](https://github.com/zitadel/nextgen/commit/659ad192b4defde50ea326e46e63663b01ff29d1) Thanks [@bastionstack](https://github.com/bastionstack)! - The console now has Teams screens. The directory lists every team in the project with its status and creation date, walking the rest with `Load more`. Opening a team shows its id and creation date beside the name, and its name can be edited and saved. `Add` opens a drawer that creates a team. Search and the status tabs are not built yet: the team query endpoint filters on creation date only, so both would narrow the loaded page while appearing to narrow the whole set.

- [#808](https://github.com/zitadel/nextgen/pull/808) [`72cfb92`](https://github.com/zitadel/nextgen/commit/72cfb928e78a96b7d47bac217f13ec8cb603851a) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add `GET /events` and `GET /events/{id}` for project audit events. List is newest-first by default (`order=desc`); pass `order=asc` for oldest-first. Callers need `events.read` (or the transitional `project.write` umbrella); pre-claim projects return an empty list or 404 until claim stamps the project team. Login/flow HTTP and `POST /projects` emit `request.api` when `project_id` is known. Path B events copy `request_id` from the HTTP request even without a token. `createFlow` stamps `flow_id` before `auth.attempt.created` so both events share it.

- [#900](https://github.com/zitadel/nextgen/pull/900) [`e26f376`](https://github.com/zitadel/nextgen/commit/e26f37617f5d3a3f92f00c07aad89a98ee9d754f) Thanks [@vitorbari](https://github.com/vitorbari)! - Nest a user's schema-defined content under `attributes`. `POST /users` takes `schema` plus an `attributes` document, and every user response carries `id`, `schema`, `attributes` and `metadata`. The user schema now validates `attributes` alone, so closed-world keywords such as `additionalProperties: false` behave as their author intended and a schema may declare a property named `id` or `metadata`. The schema pointer is named `schema` rather than `$schema`, and `POST /users` answers with the same representation a read returns.

  A user is stored as its attribute rows, so an empty `attributes` document is
  rejected with `user.invalid`, even where the schema itself accepts it. `POST
/users` also documents its `500`: when the user was created but could not be
  read back, the body carries its id in `details.user_id`, and the caller should
  fetch that user rather than repeat the create.

- [#806](https://github.com/zitadel/nextgen/pull/806) [`a5efd98`](https://github.com/zitadel/nextgen/commit/a5efd985176dc67884c5eae2b80963e64ad05783) Thanks [@grvijayan](https://github.com/grvijayan)! - `POST /sessions/query` now returns real results instead of not-implemented. Filter on `created_at`, `user_id`, and `state`, sort on `created_at` or `user_id` (newest first by default), and page with `limit` and `page_token`.

- [#848](https://github.com/zitadel/nextgen/pull/848) [`c470f07`](https://github.com/zitadel/nextgen/commit/c470f0741df9a767fda0930b8cb63a3ad607674b) Thanks [@grvijayan](https://github.com/grvijayan)! - Add `name` and `status` as filter and sort fields on `POST /teams/query`. A `name` filter matches case-insensitively with both `equals` and `contains`, because team names are unique per project case-insensitively. `status` filters on the contract's two values, `active` and `deactivated`.

  `contains` on a text field is now a case-insensitive substring match on every query endpoint, not only on teams.

  Teams pending purge no longer surface through the API: `getTeam` answers 404 for them, and `queryTeams` omits them. They previously read as `deactivated`.

- [#852](https://github.com/zitadel/nextgen/pull/852) [`0e8ac0c`](https://github.com/zitadel/nextgen/commit/0e8ac0c41c6e958fe3fc52eee8750381a8a16919) Thanks [@bastionstack](https://github.com/bastionstack)! - The account menu at the bottom of the console sidebar now opens a settings area with its own sidebar view and a row back to the portal. Both views are available expanded and collapsed.

- [#901](https://github.com/zitadel/nextgen/pull/901) [`433f81c`](https://github.com/zitadel/nextgen/commit/433f81cffc3e3e8499c555aa45b2a45aa557916f) Thanks [@vitorbari](https://github.com/vitorbari)! - User schemas can now declare `x-audit: true` on a property, allowlisting that
  attribute's value for audit event payloads. Payloads stay deny-by-default:
  without it, an attribute contributes its key but never its value.

  `x-verify`, `x-editable`, `x-sensitive` and `x-mfa` are no longer part of the
  dialect. Nothing read them. A schema that still carries one keeps validating,
  since a property accepts annotations the dialect does not name, but they are no
  longer documented or offered by editor completion.

- [#808](https://github.com/zitadel/nextgen/pull/808) [`72cfb92`](https://github.com/zitadel/nextgen/commit/72cfb928e78a96b7d47bac217f13ec8cb603851a) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Align Events API Path B payloads: create snapshots and update deltas use shared allowlisted fields (including project preview_origins and user attribute_keys / x-audit attributes); auth checks carry auth_attempt_id for SIEM join; attempt and schema create payloads stay empty with identity on event columns.

### Patch Changes

- [#875](https://github.com/zitadel/nextgen/pull/875) [`d1e967d`](https://github.com/zitadel/nextgen/commit/d1e967d74ee339f9695f73185dd3097b19f527a2) Thanks [@fforootd](https://github.com/fforootd)! - The login widget now uses clearer identifier-step copy and avoids misleading initial focus:
  - The identifier step's primary button now says "Continue" ("Weiter" /
    "Continua") instead of "Sign in". The step branches to registration when
    the email is unknown, so "Sign in" promised an outcome the step cannot
    guarantee.
  - The widget no longer paints a focus ring on the primary action when a
    page-mode flow loads on a field-less step (e.g. the passkey-first
    preset's entry step). Script-moved focus with no prior interaction
    matches `:focus-visible`, which made the ring read as a pre-selected
    state. Initial focus now lands only on input fields; step swaps keep
    moving focus to the first control, where the browser derives the ring
    from the user's actual input modality.

- [#896](https://github.com/zitadel/nextgen/pull/896) [`e146a1e`](https://github.com/zitadel/nextgen/commit/e146a1ee1da307d57285ec6c7ddafeda155e339f) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Management lists skip the authz EXISTS filter for one compile when Check already returned project-wide Allow. That skip does not re-check RSI dual-write, and a grant revoked between Check and SELECT can still appear. Forbidden lists still get the EXISTS partial view.

- [#895](https://github.com/zitadel/nextgen/pull/895) [`7f44430`](https://github.com/zitadel/nextgen/commit/7f44430c35ffbb01a14666dd43c38f0a88647482) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Management list queries now fail closed if the authz list filter is missing from the request, instead of returning every row in the project.

- [#890](https://github.com/zitadel/nextgen/pull/890) [`051ed71`](https://github.com/zitadel/nextgen/commit/051ed7162e58a0ff9fc3c488f9c747925b376b6d) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Management APIs no longer treat session, OIDC, or PAT bearers as the project secret. Only project and preview tokens mint an `sk_proj` principal. Pre-[#760](https://github.com/zitadel/nextgen/issues/760) project secrets with no Type field (`TokenTypeUnspecified`) also stop authenticating.

- [#891](https://github.com/zitadel/nextgen/pull/891) [`15fe470`](https://github.com/zitadel/nextgen/commit/15fe4707660fe2a8f62c64e5ee59e957bc3703c6) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Team service principals (`sk_team_`) can no longer act on users or teams outside the token's team, even if a project-wide grant exists. Project-scoped team-bound grants are rejected at mint time. HTTP wiring for the constraint lands in the stacked follow-ups ([#893](https://github.com/zitadel/nextgen/issues/893)–[#895](https://github.com/zitadel/nextgen/issues/895)).

- [#874](https://github.com/zitadel/nextgen/pull/874) [`c2888bd`](https://github.com/zitadel/nextgen/commit/c2888bdfd3c2a21fefd76a9b7fa80507d97cd88b) Thanks [@fforootd](https://github.com/fforootd)! - Branding asset URLs (`logo_url`, `hero_url`) may now use plain `http://` with canonical loopback hosts (`localhost`, dotted-decimal `127.0.0.0/8`, `[::1]`) so local development can serve login assets straight from the app's own dev server. The login component preserves those URLs only when it also runs on a loopback HTTP page; public pages and every other URL field remain HTTPS-only. The CLI plan, server save, editor, and component gates now enforce the same syntax and explain the carve-out when rejecting a URL.

- [#872](https://github.com/zitadel/nextgen/pull/872) [`79f5ce1`](https://github.com/zitadel/nextgen/commit/79f5ce1db6b36baab85944a667072f1936880704) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded `.zitadel/**` READMEs now show runnable `npx @zitadel/cli@<version> …` commands instead of the bare `zitadel` command, which does not exist inside a generated app. The branding dialect now explains that `layout` is the degrade preset (`centered`/`split`), not the design name — switch designs with `branding eject --design`. The branding README shows exactly where `logo_url`/`hero_url` go (and that custom fonts aren't configurable there yet), and the setup summary surfaces the `.zitadel/` customization entry points (user schema, login flow, login template) and pairs the chosen design's wizard label with its slug (e.g. "Split (reversed)" → `split-right`) so you can confirm the selection applied.

- [#889](https://github.com/zitadel/nextgen/pull/889) [`18ed11e`](https://github.com/zitadel/nextgen/commit/18ed11e03f33ef76c4bcf0f4814f9a5c7de6d640) Thanks [@fforootd](https://github.com/fforootd)! - Released Zitadel server binaries now report the published package version instead of a build timestamp, and no longer log a missing-metadata warning at startup. Source builds report the revision they were built from, and locally built Docker images identify themselves as source builds rather than claiming the published version.

- [#904](https://github.com/zitadel/nextgen/pull/904) [`aa86726`](https://github.com/zitadel/nextgen/commit/aa86726343946ea2adf10757bf47a0a9c2d71237) Thanks [@fforootd](https://github.com/fforootd)! - The console now tells an unreachable server apart from a deployment that has no
  project yet. Its boot-time configuration read (`GET /console/runtime.json`) used
  to resolve every failure — a dropped connection, a `500`, an unreadable body —
  to the same "No project yet" screen, so an outage read as missing setup and sent
  operators to run `zitadel setup` against a problem setup cannot fix. Those cases
  now render a "Server unavailable" screen naming what went wrong, with a retry
  button that re-reads the configuration in place once the server is back. A
  server that answers normally but has no project still shows the setup hint,
  unchanged.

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

- [#857](https://github.com/zitadel/nextgen/pull/857) [`009fd77`](https://github.com/zitadel/nextgen/commit/009fd774f7f59bf3cf319b9753ac81b17ac7c873) Thanks [@fforootd](https://github.com/fforootd)! - Fix the two embedded UI surfaces the server hosts.

  The console at `/ui/console/` failed to load: it sent every API request to
  `/api/*`, a path the server does not serve, so the sign-in screen showed
  "POST /api/flow returned 404". It now calls the API at the server's own root,
  where it has always been. Nothing to change on your side — `/api` was only ever
  the console dev server's path.

  The hosted sign-in page at `/ui/login/` showed "flow definition: not found"
  unless you passed `?project_id=`. It now signs into the deployment's project by
  default (the first one created, or the one pinned with
  `NEXTGEN_PLATFORM_PROJECT_ID`), and shows a short setup hint when the
  deployment has no project yet. An explicit `?project_id=` still wins.

- [#858](https://github.com/zitadel/nextgen/pull/858) [`91738b9`](https://github.com/zitadel/nextgen/commit/91738b93e445fc3dd3731a04f76fb3de24436cdb) Thanks [@fforootd](https://github.com/fforootd)! - The embedded console and the test kit's `seedUser` follow the flat-by-id management contract: path-id operations (get/delete user, list passkeys, set password, get schema, get flow definition, get/update team) no longer send a `project_id` query parameter — the server resolves the scope from the resource id itself.

- [#854](https://github.com/zitadel/nextgen/pull/854) [`a0c9fbe`](https://github.com/zitadel/nextgen/commit/a0c9fbe9b6ba36e973b219236b64741441262235) Thanks [@grvijayan](https://github.com/grvijayan)! - Ignore-case list filters (contains, starts with, ends with) now lowercase both the column and the search term inside the database. Searching for a value exactly as stored always finds the row, even when the database's LOWER disagrees with Go's lowercasing (for example C-locale PostgreSQL or SQLite).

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

- [#906](https://github.com/zitadel/nextgen/pull/906) [`af41826`](https://github.com/zitadel/nextgen/commit/af4182696e569afd78be406045108dd7f9c6675e) Thanks [@fforootd](https://github.com/fforootd)! - The hosted sign-in shell at `/ui/login/` now tells a deployment it cannot reach
  apart from one that has no project yet. Its boot-time configuration read
  (`GET /console/runtime.json`) used to resolve every failure — a dropped
  connection, a `500`, an unreadable body — to the same "No project yet" screen,
  so a server whose database was down still served the sign-in page and then told
  the people trying to sign in to run `npx @zitadel/cli setup`. Those cases now
  render a "Sign-in is unavailable" screen with a retry button that re-reads the
  configuration in place, and name the underlying failure in a secondary line for
  whoever can act on it. A deployment that answers normally but has no project
  still shows the setup hint, unchanged.

- [#908](https://github.com/zitadel/nextgen/pull/908) [`3818717`](https://github.com/zitadel/nextgen/commit/3818717d9fd079828b742adf6624955e80966308) Thanks [@fforootd](https://github.com/fforootd)! - The Zitadel server container now starts as the non-root user it ships with. It previously created a data directory next to its own entrypoint before reading configuration, which is not writable by that user, so the container exited before serving — and setting a data directory via environment or config file did not avoid it. This also fixes `zitadel start --runtime docker`, which failed the same way.

- [#855](https://github.com/zitadel/nextgen/pull/855) [`be64eaa`](https://github.com/zitadel/nextgen/commit/be64eaaf3a7348d40e95874bb13c1b341cd816ed) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Local HTTP runtimes (`http://localhost`) now omit the `Secure` flag on `_zflow` and `__nextgen_session` cookies so Safari can complete register/login; HTTPS responses still set `Secure`.

- [#885](https://github.com/zitadel/nextgen/pull/885) [`f1049fd`](https://github.com/zitadel/nextgen/commit/f1049fd1b07086ffd070ecdd0b2d80958efd72f2) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now pins the dev-server port in the scaffolded `dev` script for Next and Nuxt, so the app serves the port setup registered as the project's allowed origin. Previously a bare `next dev` / `nuxt dev` ignored that port and defaulted to 3000 — and Next silently moved to 3001 when 3000 was busy — so login rendered but the first submit failed with `origin "http://localhost:3000" is not allowed for this project`. The other frameworks already pinned the port in their own dev-server config (Vite's `server.port` + `strictPort`, Angular's `serve.options.port`) and are unchanged. An explicit port also turns a busy port into a loud `EADDRINUSE` instead of a silent move to a rejected origin.

  `doctor` verifies that dev script against the port recorded as the development issuer, so a script moved to another port is reported as an unapplied config edit and `doctor --fix` restores the registered port. `eject` now lists `package.json` among the edits it cannot auto-revert.

  A login that cannot start — a rejected origin being the most common cause — now reports the failure inside the login card instead of leaving a bare line of text on an otherwise empty page.

## 0.1.0-alpha.18

### Minor Changes

- [#737](https://github.com/zitadel/nextgen/pull/737) [`a964309`](https://github.com/zitadel/nextgen/commit/a9643097df1fbbf1ca339ed8b7271e4271616b0d) Thanks [@grvijayan](https://github.com/grvijayan)! - Add a team delete endpoint to the API. Deleting a team deactivates it and cascades to its memberships and lifecycle-owned users.

- [#677](https://github.com/zitadel/nextgen/pull/677) [`35d287f`](https://github.com/zitadel/nextgen/commit/35d287ff5bb092bcdee4861fd2ec268efbec6b2d) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add authorization MVP storage: resource_scope_index, system catalog seed, assignments, membership edges, and dual-write hooks.

- [#739](https://github.com/zitadel/nextgen/pull/739) [`7120ce3`](https://github.com/zitadel/nextgen/commit/7120ce328eb9c63bbc6ff0bad0465c7f1f49e602) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add the project claim lifecycle endpoints to the API: `POST /projects/{project_id}/claim/init`, `GET /projects/{project_id}/claim/status`, and `POST /projects/{project_id}/claim/complete`, with matching methods on the generated `@zitadel/api` client. These let a developer start a claim from the CLI, poll its status, and finish it from the browser. The status response is modelled as discriminated `pending`/`completed` variants, and the contract carries the `proj.already_claimed` (409) and `proj.claim_expired` (410) error codes plus `429` rate-limit responses on polling and completion. The server handlers arrive separately, so the operations currently respond `501 Not Implemented`.

- [#700](https://github.com/zitadel/nextgen/pull/700) [`0142d94`](https://github.com/zitadel/nextgen/commit/0142d9406d0a641858d2731fcabe2561a57edf27) Thanks [@bastionstack](https://github.com/bastionstack)! - Delete a user from the console. The users list gains a Delete action that asks you to type DELETE to confirm, then permanently removes the user along with their sessions and grants.

- [#706](https://github.com/zitadel/nextgen/pull/706) [`2fdb22e`](https://github.com/zitadel/nextgen/commit/2fdb22e76f3ca512864321a729860668d2370b70) Thanks [@bastionstack](https://github.com/bastionstack)! - The console's user detail screen now shows a user's profile as their schema defines it, split across Overview and Authentication tabs, with their registered passkeys and an action to delete the user. Profile values are read-only for now, because the API has no endpoint for updating a user.

- [#701](https://github.com/zitadel/nextgen/pull/701) [`4fdaf16`](https://github.com/zitadel/nextgen/commit/4fdaf16c6d0ea354477665049b428f34b055ef8e) Thanks [@bastionstack](https://github.com/bastionstack)! - The console's users list now takes its columns from the user schema, so it shows the attributes your schema actually defines instead of a fixed set. Users whose schema omits a column render it as empty rather than blank.

- [#762](https://github.com/zitadel/nextgen/pull/762) [`f7b2049`](https://github.com/zitadel/nextgen/commit/f7b2049eee601843e58dc96606690e6d49863fc4) Thanks [@bastionstack](https://github.com/bastionstack)! - The console now has User schema screens under Users. The list shows every schema
  in the project with the attributes it collects, its enabled sign-in methods, and
  the id and creation date that identify it. Opening one shows its fields as a
  `FIELD | TYPE | REQ.` table — nested objects drill in — beside the document
  itself as JSON or YAML with a copy button, and a second tab listing each sign-in
  method the schema declares as enabled or disabled. Schemas stay read-only in the
  console; the viewer names the CLI command that applies a change instead.

- [#637](https://github.com/zitadel/nextgen/pull/637) [`7ea32f8`](https://github.com/zitadel/nextgen/commit/7ea32f82b582e37944535b537940f035bdda8cde) Thanks [@wim07101993](https://github.com/wim07101993)! - Add `DELETE /users/{user_id}` to delete a user from a project. Requires an OAuth2 bearer with the `user.write` scope and returns `204 No Content`.

- [#663](https://github.com/zitadel/nextgen/pull/663) [`de02bfc`](https://github.com/zitadel/nextgen/commit/de02bfcce196d07aedd44388895c6e8bd98a87a5) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Server assigns every resource primary key in storage dialects as a prefixed opaque string (Postgres/SQLite ULID, Spanner UUID v4); SQL no longer uses IDENTITY defaults, and create APIs do not accept client primary keys.

- [#777](https://github.com/zitadel/nextgen/pull/777) [`1f66979`](https://github.com/zitadel/nextgen/commit/1f6697956ee81a5a28812905283ddb94f649250f) Thanks [@wim07101993](https://github.com/wim07101993)! - Add operation-specific error response schemas to the OpenAPI spec, so the
  generated client exposes typed error models per endpoint.

  Each operation's error set is inferred from the implementation rather than a
  hand-maintained doc comment, and the inference now starts at the API handler
  instead of the service it calls. That closes two gaps where an endpoint could
  return an error its schema did not list — the authorization guard's
  `not_found` / `permission_denied`, raised before any service is reached, and
  the transport's `auth.unauthorized` / `req.invalid`, raised before a handler
  runs at all. Because the generated client discriminates the error response on
  `code`, an omitted code made a real response fail to decode instead of
  surfacing as the error it is.

  `auth.unauthorized` is listed only where the operation declares a security
  requirement, so the health probes and the pre-authentication flow steps no
  longer advertise an answer they cannot give.

- [#640](https://github.com/zitadel/nextgen/pull/640) [`e0b8d3d`](https://github.com/zitadel/nextgen/commit/e0b8d3d66356f80d658198edccca3d6d77077c29) Thanks [@wim07101993](https://github.com/wim07101993)! - Add `GET /users/{user_id}/passkeys` to list a user's registered passkeys,
  returning each passkey's `id`, `name`, and `created_at`. Requires an OAuth2
  bearer with the `user.read` scope.

  Registered passkeys now get a name of their own instead of reusing the user's
  display name, which was the same for every passkey a user registered (and empty
  whenever the flow collected no identifier). A passkey takes the name the
  registering caller supplies, and otherwise one derived from the credential
  itself: `Security key`, `Synced passkey`, or `Device-bound passkey`.

- [#752](https://github.com/zitadel/nextgen/pull/752) [`97470b2`](https://github.com/zitadel/nextgen/commit/97470b2d51fdf815463336ffe7999f864e510f13) Thanks [@wim07101993](https://github.com/wim07101993)! - New endpoint `GET /users/{user_id}/teams` serves a user's team roster, so a
  client can finally get from a user to the teams they belong to.

  Each entry is `{ id, name, membership_status, created_at, updated_at }`. The
  team's **name** travels with the entry, so a page of the roster renders without
  a follow-up `POST /teams/query` per row. Entries come back ordered by team name
  and page with `limit` / `page_token` like the other list endpoints;
  memberships the user was removed from are not returned. An unknown user is a
  404, which is a different answer from a user with an empty roster.

  The user read endpoints (`GET /users`, `GET /users/{user_id}`,
  `GET /users/me`) also gain `metadata.lifecycle_owner_team_id` — the single team
  that owns the user's identity lifecycle, or `null` when the user is self-owned.
  That is a different concept from the roster and the two need not agree
  (ADR 024): roster membership is collaboration, lifecycle ownership decides who
  may deprovision the user. The roster itself stays out of the user payload; it
  is unbounded, so it gets its own paginated resource.

- [#580](https://github.com/zitadel/nextgen/pull/580) [`e58a4c1`](https://github.com/zitadel/nextgen/commit/e58a4c1161d11d519d04cb944ab2875270ddc8c2) Thanks [@fforootd](https://github.com/fforootd)! - The management API (schemas, flow definitions, users, teams, project
  queries — the operator plane of ADR 036) now enforces the access model
  settled for branding in ADR 037, closing two holes:
  - **Project binding with anti-oracle responses.** Every management
    operation requires the bearer to be bound to the requested project;
    before, any project's secret could read and write any other project's
    schemas, flow definitions, users, and teams (including setting user
    passwords). Foreign projects answer exactly like nonexistent ones, so
    project ids cannot be probed.
  - **The browser plane is locked out.** The preview secret ships to
    visitors' browsers by design (`project.read` only); it can no longer
    call any management operation — previously it could create schemas,
    manage flow definitions, list users, and set passwords. Denials are
    `403 <resource>.permission_denied`.

  Contract fixes that ride along: `createTeam` was declared `security: []`
  (callable with no credential at all) and now requires the bearer with
  `team.write`; the drifted `users.read`/`teams.read` scope names are
  normalized to `user.read`/`team.read`; the oauth2 scheme's scope
  registry now lists the team and flow-definition scopes. `project.write`
  implies the finer per-resource scopes until ADR 036's credential planes
  make them mintable.

- [#645](https://github.com/zitadel/nextgen/pull/645) [`1d32433`](https://github.com/zitadel/nextgen/commit/1d324331491e672473352f71c4e4cec59450a4cf) Thanks [@livio-a](https://github.com/livio-a)! - Align OpenAPI OAuth scopes with the permission catalog: rename plural resource scopes to singular and declare session, auth_attempt, and project-scoped configuration scopes.

  **Breaking change for clients requesting the old scope names.** `flow_definitions.read`, `flow_definitions.write`, `flow_definitions.delete`, `sessions.read`, `sessions.write`, `auth_attempts.read`, and `auth_attempts.write` are renamed to their singular forms (`flow_definition.*`, `session.*`, `auth_attempt.*`). Requests minted against the plural names must be updated.

- [#764](https://github.com/zitadel/nextgen/pull/764) [`77ceae3`](https://github.com/zitadel/nextgen/commit/77ceae3368cd5c0bb3ad691d31544b0453782b17) Thanks [@grvijayan](https://github.com/grvijayan)! - Rename the last camelCase wire fields in the OpenAPI spec to snake_case, so the whole API uses one convention.

  **Breaking:** every renamed property changes on the wire. An unknown property is dropped rather than rejected, so a client left on the old names sends and reads silently empty values instead of failing loudly — update all of them together.
  Dropped request fields fall back to their schema default, not to empty. `seed_defaults`
  defaults to `true` and `is_change_required` to `false`, so an old client gets the project
  resources it opted out of and loses the forced password change it asked for.

  Request and response properties:
  - `POST /projects` request: `previewOrigins` → `preview_origins`, `seedDefaults` → `seed_defaults`
  - `POST /projects` response: `projectSecret` → `project_secret`, `previewSecret` → `preview_secret`, `previewOrigins` → `preview_origins`, `createdAt` → `created_at`
  - `GET /projects/{project_id}` and the project query response: `previewOrigins` → `preview_origins`, `createdAt` → `created_at`, `updatedAt` → `updated_at`
  - Team responses: `createdAt` → `created_at`, `updatedAt` → `updated_at`
  - User `metadata`: `createdAt` → `created_at`, `updatedAt` → `updated_at`
  - `PUT /users/{user_id}/password` request: `isChangeRequired` → `is_change_required`
  - `GET /schemas` response items: `createdAt` → `created_at`

  Filter and sort field values (the enum value, not the property name): `POST /projects/query` and `POST /teams/query` take `created_at` instead of `createdAt` in `filter[].field` and `sorting.field`. An old `createdAt` value is now rejected as an invalid enum value.

  Stored user-schema documents are unaffected: `objectType` and `metaSchema` keep their names, since they are schema content rather than envelope fields.

- [#736](https://github.com/zitadel/nextgen/pull/736) [`d419841`](https://github.com/zitadel/nextgen/commit/d4198416f65fc5ac7182a5ccf9cb247bf07b4922) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Flag-gated platform project bootstrap: setting `platform.bootstrap_project: true` (env `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT`) makes the server idempotently ensure the built-in platform project (`proj_platform`) exists at startup and resolves it as the default. Off by default; needs no `platform.project_id`. `platform.project_id` remains the standalone pin to an existing project and, when set, must be a `proj_`-prefixed id.

- [#638](https://github.com/zitadel/nextgen/pull/638) [`de68ead`](https://github.com/zitadel/nextgen/commit/de68ead4bf02de17069185c46a71d1d7a98b1345) Thanks [@grvijayan](https://github.com/grvijayan)! - Serve the project management endpoints: `getProject` now returns the full project state, `patchProject` renames a project, and `queryProjects` lists the project the caller's secret is bound to. Invalid list requests (bad page token, unusable filter value) answer 400 instead of 500.

- [#601](https://github.com/zitadel/nextgen/pull/601) [`8197eea`](https://github.com/zitadel/nextgen/commit/8197eea30f65ac668554cb2caced367f3627bc36) Thanks [@grvijayan](https://github.com/grvijayan)! - Add a `name` column to the projects table and make project deletion cascade to all project-scoped tables via foreign keys, including team memberships.

- [#649](https://github.com/zitadel/nextgen/pull/649) [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785) Thanks [@wim07101993](https://github.com/wim07101993)! - Give every project a full key set at creation. The project key encryption key (KEK) now wraps purpose-scoped keys — token, secret and cookie encryption plus an EdDSA token signing key — and callers resolve them by purpose instead of sharing a single data-encryption key. Adds a `signing_keys` table and per-purpose "one active key per project" constraints.

- [#579](https://github.com/zitadel/nextgen/pull/579) [`734ed68`](https://github.com/zitadel/nextgen/commit/734ed68ef444c9b932f561fbda4feb371336d06d) Thanks [@grvijayan](https://github.com/grvijayan)! - Add Update, List, and Delete to the project service layer.

- [#617](https://github.com/zitadel/nextgen/pull/617) [`40c8537`](https://github.com/zitadel/nextgen/commit/40c8537efc12203fce05855b9536500a4a78621a) Thanks [@peintnermax](https://github.com/peintnermax)! - Add publishable-key support (ADR 036, first slice): `configureZitadel()` and the `ZitadelProject` handle accept an optional browser-safe `publishableKey`, which `getApi()` sends as the bearer on every call from that handle — enabling the browser to authenticate the handoff exchange without server-side secret injection. The server's console runtime document (`GET /console/runtime.json`) now serves the default project's publishable key (the origin-scoped preview credential, `project.read` only) alongside the project id, and the embedded console's login widget uses it.

- [#783](https://github.com/zitadel/nextgen/pull/783) [`418457f`](https://github.com/zitadel/nextgen/commit/418457f7407c712f3ff02b30df014fbf12e03d23) Thanks [@vitorbari](https://github.com/vitorbari)! - A user schema property name must be a single attribute name and cannot contain
  a dot. The rule lives in the user-schema meta-schema and its OpenAPI mirror, so
  an editor validating against the shipped dialect flags it while authoring, and
  the server rejects it on create.

  Nested properties are validated as properties: each is an object describing one
  attribute, with its annotations checked. Generated clients type a user
  property's nested `properties` map as a map of user properties.

- [#761](https://github.com/zitadel/nextgen/pull/761) [`b5b9b6e`](https://github.com/zitadel/nextgen/commit/b5b9b6eeaf3d09ccffc41812db4c339a1c1faf7b) Thanks [@vitorbari](https://github.com/vitorbari)! - The flow engine now persists a session as soon as a flow starts: an anonymous
  `building` session is created (or the client-supplied one reused), and its
  auth-attempt links to it so exchange upgrades that same session in place to
  `active` instead of creating a second one. An abandoned `building` session past
  its TTL now reports `expired`.

- [#669](https://github.com/zitadel/nextgen/pull/669) [`034b966`](https://github.com/zitadel/nextgen/commit/034b9662fe3572a525fc0c2974512ec0cd906187) Thanks [@livio-a](https://github.com/livio-a)! - Gate the operator session endpoints `GET /sessions`, `GET /sessions/{session_id}` and `DELETE /sessions/{session_id}`, which previously accepted any decryptable token and used the request's `project_id` unchecked. They now require a bearer bound to the requested project **and** an explicit `session.*` scope.

  **Breaking:** the legacy `project.write` umbrella does not reach session management, because revoking sessions logs end users out rather than administering a project. No credential mints `session.*` yet, so these three endpoints answer `sess.permission_denied` (403) until the credential planes issue app-plane scopes. Session creation, handoff exchange, and the cookie-bound `/sessions/me` pair are unaffected.

- [#757](https://github.com/zitadel/nextgen/pull/757) [`c39d501`](https://github.com/zitadel/nextgen/commit/c39d501ebb4ba36c8a6589985e9107a56fe6dce9) Thanks [@grvijayan](https://github.com/grvijayan)! - Session listing moved from `GET /sessions` to `POST /sessions/query`. Pass the project as the required `project_id` query parameter, page with `limit` and `page_token`, filter on `created_at`, `user_id`, and `state`, and sort on `created_at` or `user_id`. The operation still answers not-implemented, so this is the contract to build against rather than a working list.

- [#665](https://github.com/zitadel/nextgen/pull/665) [`d594f00`](https://github.com/zitadel/nextgen/commit/d594f00cd1b5acf8c002e9f034b3a7faca1d6555) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Use SQLite (modernc.org/sqlite, no CGO) as the zero-config local database instead of embedded Postgres. Persist at `<server.data_dir>/zitadel.db`; override with `database.sqlite:`.

- [#728](https://github.com/zitadel/nextgen/pull/728) [`09c753e`](https://github.com/zitadel/nextgen/commit/09c753eb59e0fa0cd70446a77202dc8207b1a1c1) Thanks [@IAM-marco](https://github.com/IAM-marco)! - You can now list the teams of a project with `POST /teams/query`. Pass the project as the required `project_id` query parameter, page through results with `limit` and `page_token`, and filter or sort by `createdAt`. Every team in the result carries its `status`, and deactivated teams are returned alongside active ones. The endpoint needs the same read access as `GET /teams/{team_id}`.

- [#646](https://github.com/zitadel/nextgen/pull/646) [`fd31b20`](https://github.com/zitadel/nextgen/commit/fd31b20c79de2c1d14c42aa48fab6e856e848775) Thanks [@grvijayan](https://github.com/grvijayan)! - Teams now carry a name. It is required when creating a team and is returned by the create and get team endpoints. A team name is 1 to 200 characters. Team and project names are trimmed of surrounding whitespace, and whitespace-only names are rejected. Team names must be unique within a project, ignoring case. The same name can still be used in different projects.

- [#679](https://github.com/zitadel/nextgen/pull/679) [`58696a0`](https://github.com/zitadel/nextgen/commit/58696a06cadcf118aaac866151bffed093016423) Thanks [@grvijayan](https://github.com/grvijayan)! - Teams now expose their lifecycle status. `status` is `active` or `deactivated` and is returned by the create, get and update team endpoints. A deactivated team is still readable through `GET /teams/{team_id}`, so it can be told apart from an active one. Create now returns the same team state as get and update, so its response also carries `updatedAt`.

- [#672](https://github.com/zitadel/nextgen/pull/672) [`f2cec14`](https://github.com/zitadel/nextgen/commit/f2cec1417437c4f7d33dc4bd2281b802cfebe406) Thanks [@grvijayan](https://github.com/grvijayan)! - Rename a team with `PATCH /teams/{team_id}`. The name is trimmed and must be 1 to 200 characters. It must be unique within the project ignoring case, so a taken name returns 409. Only active teams can be renamed: a deactivated or unknown team returns 404. `createTeam` now declares its 403 and 404 responses, which were missing from the contract. The team response schema is now shared between `getTeam` and `updateTeam`, renaming the generated `GetTeamResponse` type to `TeamResponse`.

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

- [#760](https://github.com/zitadel/nextgen/pull/760) [`286cf4a`](https://github.com/zitadel/nextgen/commit/286cf4a37746c6ac7ae70864e1106f18d5895991) Thanks [@wim07101993](https://github.com/wim07101993)! - Tokens can now be revoked, and revocation is enforced when they are verified.

  Previously a token was accepted on decryption alone. Decryption proves only that
  this deployment minted the token — it says nothing about whether the grant still
  stands. Revoking a session deleted the session row but left its token record
  behind, and `GET /users/me` reads the user named in the token without checking
  that the session still exists, so a revoked session's cookie kept working until
  its own expiry passed. It no longer does.
  - **Verification resolves the token id.** For revocable token types the verifier
    looks up the token's `jti` and rejects it when the record is expired or gone.
    Only the id is stored — never the token, and never a hash of it (ADR 029).
  - **Revocation deletes the record.** A revoked token resolves to nothing, which
    is the same answer an unknown token gets — all a bearer should learn either
    way — and the tokens table keeps no rows that grant anything (ADR 037).
  - **Deleting a session revokes the tokens it issued**, in one transaction, so no
    token record outlives the session it authenticates. Rotating a session token
    likewise revokes its predecessor, so a rotated-out token stops working the
    moment its successor is issued.
  - **Project and preview secrets are revocable.** They are now issued with a
    stored `jti`, so a leaked secret can be retired instead of living forever —
    these credentials have no expiry of their own. The console's publishable key
    is the project's preview credential re-encrypted, not a new one per request,
    so revoking the preview secret retires the published key with it.

  Expired records are never honoured — verification checks `expires_at` too. There
  is no background sweeper yet, so records that expired without being revoked
  accumulate; purging them once they are past `expires_at` is safe (verification
  already rejects them) and is tracked in zitadel/nextgen#800.

  **Compatibility:** project secrets issued before this change carry no `jti`.
  They keep working — they cannot be forged without the encryption key — but
  cannot be revoked until they are reissued. Rotate any secret you need to be able
  to revoke. Session tokens already carried a `jti` and are unaffected.

- [#721](https://github.com/zitadel/nextgen/pull/721) [`2975c4d`](https://github.com/zitadel/nextgen/commit/2975c4dabec68ac1a8569d6a34960de50dced1b8) Thanks [@wim07101993](https://github.com/wim07101993)! - Every user the API returns now carries its `id` and a read-only `metadata`
  object with `createdAt`, `updatedAt`, and `status` (`active`, `suspended`,
  `deactivated`, or `pending_purge`). `GET /users`, `GET /users/{user_id}`, and
  `GET /users/me` all serve this same typed `User` shape instead of an untyped
  object, so the generated clients describe the fields rather than handing back a
  free-form map.

  Two changes to `GET /users` need action:
  - Pagination moved from `offset` to `page_token`. Pass the `next_page_token`
    from the previous response instead of an offset; `offset` no longer exists.
    `limit` is unchanged.
  - The response is an object — `{ "users": [...], "next_page_token": "..." }` —
    rather than a bare array, and users come back newest-first instead of
    oldest-first. `next_page_token` is absent on the last page.

  `POST /users` now rejects a body that sets `id` or `metadata`; both are
  server-owned.

### Patch Changes

- [#628](https://github.com/zitadel/nextgen/pull/628) [`8dadbd8`](https://github.com/zitadel/nextgen/commit/8dadbd8cdeabc7c289c7bef8ccce3d779a43e7c4) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add the claim_challenges table (Postgres and Spanner) for the claim lifecycle (ADR 041).

- [#740](https://github.com/zitadel/nextgen/pull/740) [`04e77a7`](https://github.com/zitadel/nextgen/commit/04e77a712edac7f9b486a6014134ddfc7cb71190) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add claim challenge storage statements (create, get, mark completed) and the personal-team lookup across Postgres, Spanner, and SQLite, groundwork for the claim lifecycle (ADR 046).

- [#594](https://github.com/zitadel/nextgen/pull/594) [`c704fea`](https://github.com/zitadel/nextgen/commit/c704fea9f7d5f9ac037190b9979f4a897d3cd770) Thanks [@fforootd](https://github.com/fforootd)! - Load real users in the Console user list and link each entry to its detail view.

- [#794](https://github.com/zitadel/nextgen/pull/794) [`b403dc4`](https://github.com/zitadel/nextgen/commit/b403dc48830d54c96f650a0e8584a13cd4abf6f3) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Reject keyset page tokens whose sort direction no longer matches, and coerce credential resource IDs as strings so cursor paging no longer fails after the first page.

- [#778](https://github.com/zitadel/nextgen/pull/778) [`2c63b47`](https://github.com/zitadel/nextgen/commit/2c63b47c025e1255683b0b8cd2c48a3e25f79b3a) Thanks [@wim07101993](https://github.com/wim07101993)! - Drop the OIDC/OAuth surface from the OpenAPI contract. The spec described
  discovery, authorize, token, keys, userinfo, revoke, introspect, device
  authorization, and end-session endpoints that this server does not serve,
  so the generated clients advertised operations that could never succeed.

  Removed operations from the generated `@zitadel/api` client:
  - `getOpenIDConfiguration`, `authorizeGet`, `authorizeDevice`, `getToken`,
    `getUserInfo`, `getKeys`, `revokeToken`, `introspect`, `endSession`
  - `submitFlowEvent` (`POST /flow/{id}/event`)
  - `activateFlowDefinition` / `deactivateFlowDefinition`
    (`POST /flow_definitions/{id}/activate` and `/deactivate`)

  The `usernamePassword` security scheme is gone with them; `oauth2` and
  `nextgenSession` are unchanged.

  Sign-out is the `revokeMySession` operation (`DELETE /sessions/me`). JWKS
  for local development is still served by `@zitadel/api-mock` at
  `/auth/keys`, but as a mock-only route rather than a contract operation.

- [#770](https://github.com/zitadel/nextgen/pull/770) [`2019602`](https://github.com/zitadel/nextgen/commit/20196023ec4ccd9cfe55c205537f85ddb487fe8f) Thanks [@grvijayan](https://github.com/grvijayan)! - A session's `state` is now one of `building`, `active`, or `expired`. The `revoked` state is gone from the session response and from the `state` filter of `POST /sessions/query`.

- [#691](https://github.com/zitadel/nextgen/pull/691) [`6652e57`](https://github.com/zitadel/nextgen/commit/6652e57b6ede15d921de029fff6aea2a7315875d) Thanks [@fforootd](https://github.com/fforootd)! - Pick the embedded Postgres port from a fixed block below the OS ephemeral range so concurrent processes' outbound connections can no longer steal it between allocation and the postmaster bind, which made `zitadel start` fail with "Local Zitadel server process exited before becoming healthy" under parallel load.

- [#404](https://github.com/zitadel/nextgen/pull/404) [`ca91e8f`](https://github.com/zitadel/nextgen/commit/ca91e8f0368a59f9b96df2f380ec708b3b678f6c) Thanks [@vitorbari](https://github.com/vitorbari)! - Flow engine: validate boolean and enum (select) user-schema fields at the flow step.

  The field validator now accepts a real JSON boolean for `checkbox` fields (and
  rejects a string), enforces a property's `const` (e.g. a must-accept terms
  checkbox pinned to `true`), and enforces `required` fields — both on the submit
  action and on the passkey-register issue leg. Previously these only failed later
  when `create_user` validated the user against the schema; a missing required
  field, an unticked must-accept box, or an unselected required dropdown now
  surfaces as a per-field step error instead.

- [#583](https://github.com/zitadel/nextgen/pull/583) [`63490d7`](https://github.com/zitadel/nextgen/commit/63490d715f92a1a1726b8a6c12c6afe7de52c19c) Thanks [@livio-a](https://github.com/livio-a)! - Migrate flow runtime errors to `flow.*` domain sentinels with fixed public messages (ADR 030). Wire codes change from ad-hoc strings (`flow_cookie_invalid`, `invalid_action`, …) to stable `flow.cookie_invalid`, `flow.invalid_action`, and related codes; API responses no longer echo wrapped `err.Error()` text for those paths.

- [#772](https://github.com/zitadel/nextgen/pull/772) [`f720dbb`](https://github.com/zitadel/nextgen/commit/f720dbb5b2a8ea974bad87263bd3e1e0fd377eca) Thanks [@vitorbari](https://github.com/vitorbari)! - Sessions created by the flow engine now record the request's device context (the
  `User-Agent` header and client IP), so flow-originated sessions no longer show
  blank device info. The user agent is captured at flow start and survives the
  handoff exchange; supplying an existing session leaves its user agent untouched.

- [#719](https://github.com/zitadel/nextgen/pull/719) [`b37f23b`](https://github.com/zitadel/nextgen/commit/b37f23bc68cce7ba2ed0f0c2aac081de73f1c70d) Thanks [@fforootd](https://github.com/fforootd)! - Session-state reads now bypass caches and only canonical Zitadel 401/404 error
  responses are treated as signed out, including expired or superseded session
  cookies. The browser-only `getSession` helper and its options type now live on
  the dedicated `@zitadel/sdk-next/session` entry instead of the package root.
  Framework proxies attach the project secret only to the exact
  `POST /sessions/exchange` handoff operation, so browser-reachable public and
  management paths no longer receive an infrastructure-supplied operator
  credential. After upgrading the CLI, run `zitadel doctor --fix` to migrate the
  legacy managed Vite and Angular proxy hooks. Doctor warns when an unrecognized
  proxy may still over-forward the project secret; custom proxy implementations
  remain user-owned and must be reviewed manually.

- [#799](https://github.com/zitadel/nextgen/pull/799) [`14aacb5`](https://github.com/zitadel/nextgen/commit/14aacb59c16a6a4c30ebf905e98c2d21acaa5ef2) Thanks [@livio-a](https://github.com/livio-a)! - Add structured `details.field` on flow `Fields` value decode errors and document the API `details` producer contract (ADR 030 / [#585](https://github.com/zitadel/nextgen/issues/585) task B).

- [#566](https://github.com/zitadel/nextgen/pull/566) [`def4e92`](https://github.com/zitadel/nextgen/commit/def4e92e92e54fbe8bb149c5eb9e72c0c2da1e9c) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate JSON schema storage from v1 repository helpers to v2 typed statements.

- [#584](https://github.com/zitadel/nextgen/pull/584) [`c0336d4`](https://github.com/zitadel/nextgen/commit/c0336d4dfe539f62a9bbbad35095236d2ba5c2f1) Thanks [@livio-a](https://github.com/livio-a)! - Normalize ogen decode/validation failures to the stable `req.invalid` domain message, and name the offending field on flow `Fields` value decode errors without echoing `json.Unmarshal` parser text (ADR 030).

- [#569](https://github.com/zitadel/nextgen/pull/569) [`39e5a20`](https://github.com/zitadel/nextgen/commit/39e5a20bce36555f0269febd04acf4e5c0acf9e3) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate passkey registration persistence from the v1 repository to storage v2 statements (PostgreSQL and Spanner).

- [#625](https://github.com/zitadel/nextgen/pull/625) [`a87a614`](https://github.com/zitadel/nextgen/commit/a87a614433c19ead251de28d5ebd3435aff9dcba) Thanks [@grvijayan](https://github.com/grvijayan)! - `queryProjects` now requires the `project.write` scope. Its contract still
  declared `project.read`, the browser-plane preview secret's scope, which must
  not gate an operator read — aligning it with the project management access
  model from ADR 036.

- [#554](https://github.com/zitadel/nextgen/pull/554) [`417a378`](https://github.com/zitadel/nextgen/commit/417a3786aaa1d77c041fe679ca1fcdafc8ef6ce8) Thanks [@grvijayan](https://github.com/grvijayan)! - Project creation now uses the project name from the request instead of a
  placeholder, and validates it is non-empty.

- [#724](https://github.com/zitadel/nextgen/pull/724) [`0f94093`](https://github.com/zitadel/nextgen/commit/0f94093d6f1909ce314c9c45d95703cefff6efd4) Thanks [@fforootd](https://github.com/fforootd)! - The Nuxt server middleware no longer reports an anonymous session as signed in. When the backend confirms an opaque session token but the session has not verified a user factor yet, `event.context.nextgenAuth` is now unauthenticated instead of carrying a placeholder `"unknown"` user id that no route handler could resolve. The live session's cookie is left in place so an in-progress login can still complete it — only dead credentials are cleared from the browser.

  The server also stops silently accepting invalid default flow definitions: validation errors raised while building them are now returned instead of discarded, and a metrics exporter that fails to configure now reports the error rather than starting with metrics quietly disabled.

- [#658](https://github.com/zitadel/nextgen/pull/658) [`658ce78`](https://github.com/zitadel/nextgen/commit/658ce78926b96240bcae583fee2e042283991b30) Thanks [@livio-a](https://github.com/livio-a)! - Stop `DELETE /sessions/{session_id}` from clearing the caller's `__nextgen_session` cookie. Revoking a session by id is an operator action on someone else's session, so clearing the caller's cookie would sign the operator out; in the console it would destroy the admin's own session once the session list is wired to a live backend. Cookie clearing now happens only on `DELETE /sessions/me`, which acts on the cookie's own session.

- [#649](https://github.com/zitadel/nextgen/pull/649) [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785) Thanks [@wim07101993](https://github.com/wim07101993)! - Support rotatable master keys. The master key wrapping each project's key encryption key (KEK) is configured under `server.master_keys`, and wrapped keys are re-encrypted under a replacement master key on startup, with new `domain.EncryptionKey` handling for encrypt/decrypt/rotation, storage v2 crypto-key persistence for PostgreSQL and Spanner, and dedicated error definitions (`encryption_key-*`).

- [#593](https://github.com/zitadel/nextgen/pull/593) [`6394228`](https://github.com/zitadel/nextgen/commit/6394228f61426eed4bd28d0df781a98b42a9ac95) Thanks [@fforootd](https://github.com/fforootd)! - Security: update DOMPurify in `@zitadel/components` and gRPC in `@zitadel/server`, and refresh vulnerable workspace dependencies tracked by Dependabot.

- [#582](https://github.com/zitadel/nextgen/pull/582) [`ff6fc16`](https://github.com/zitadel/nextgen/commit/ff6fc16df33a597ef68a6174f4ecd74a9cfcecca) Thanks [@fforootd](https://github.com/fforootd)! - Serialize concurrent schema migrations sharing one database: Postgres takes a session advisory lock and Spanner claims a lease row, so several server nodes (or parallel test packages) starting at once migrate exactly once instead of racing goose's DDL.

- [#768](https://github.com/zitadel/nextgen/pull/768) [`fa907c2`](https://github.com/zitadel/nextgen/commit/fa907c2272b2b4d54974b0510240f6225b7fece6) Thanks [@vitorbari](https://github.com/vitorbari)! - Session deletion is idempotent. `DELETE /sessions/{id}` and `DELETE /sessions/me`
  return `204` when the session is already gone (instead of `404`), and the
  endpoints no longer advertise the `409 already revoked` / `state: revoked`
  soft-revoke semantics — a deleted session is removed, not marked revoked.

- [#795](https://github.com/zitadel/nextgen/pull/795) [`4f4a97e`](https://github.com/zitadel/nextgen/commit/4f4a97e568268ed3c9ba30dca97b3d31a2d2edb1) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Fix sign-in intermittently failing with a session exchange conflict on Spanner. Spanner
  aborts read-write transactions when they contend, and the client retries them
  automatically, but the session exchange discarded the abort while reporting the
  conflict, so the retry never ran and the request failed instead. Read-write
  transactions also now run under a default 30 second deadline, so a contended
  transaction fails clearly rather than retrying indefinitely.

- [#573](https://github.com/zitadel/nextgen/pull/573) [`929d158`](https://github.com/zitadel/nextgen/commit/929d158371f9750410d255c631327ec042dfa9c0) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Wrap Spanner CreateAuthAttempt attempt and check inserts in one read-write transaction.

- [#641](https://github.com/zitadel/nextgen/pull/641) [`ff0a47d`](https://github.com/zitadel/nextgen/commit/ff0a47d4cc676be93d563251468e43fad03e21b0) Thanks [@grvijayan](https://github.com/grvijayan)! - Fix cursor pagination on Spanner for lists ordered by more than one column. GoogleSQL defines no ordering over structs, so the row-value comparison the cursor compiles to was rejected and the second page failed. It is now expanded into its lexicographic form.

- [#664](https://github.com/zitadel/nextgen/pull/664) [`f61eeb0`](https://github.com/zitadel/nextgen/commit/f61eeb0705d9dc3f0bfc83c1fe365e34ac945a50) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Map Spanner foreign-key (and related) integrity failures to the same typed storage errors as Postgres.

- [#815](https://github.com/zitadel/nextgen/pull/815) [`9cf915b`](https://github.com/zitadel/nextgen/commit/9cf915bb67579cdfbac4211df7634c59d38be738) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Report a contended database transaction as a retryable failure instead of an
  unexplained internal error. A read-write transaction that used up its retry
  budget under contention returned HTTP 500 with no detail and nothing in the
  logs; it now returns HTTP 503 with an `unavailable` code, and the server logs a
  warning naming the elapsed time. The retry budget itself is unchanged in
  production at 30 seconds, and is looser against the Cloud Spanner emulator,
  which serializes transactions process-wide and can starve a long one for
  reasons that do not apply to a real instance.

- [#733](https://github.com/zitadel/nextgen/pull/733) [`1b80119`](https://github.com/zitadel/nextgen/commit/1b801198ab2a5355b6f6265a38799bb126764c39) Thanks [@grvijayan](https://github.com/grvijayan)! - Enforce the 200 character team name limit in the SQLite schema, matching Postgres and Spanner.

- [#573](https://github.com/zitadel/nextgen/pull/573) [`929d158`](https://github.com/zitadel/nextgen/commit/929d158371f9750410d255c631327ec042dfa9c0) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate AuthAttemptService to AuthAttemptStatements (PostgreSQL and Spanner).

- [#570](https://github.com/zitadel/nextgen/pull/570) [`47bcb8f`](https://github.com/zitadel/nextgen/commit/47bcb8fa24473ad81bf56c9c890c7e0fd7f6b1f3) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate flow definition storage from v1 repository helpers to v2 typed statements.

- [#572](https://github.com/zitadel/nextgen/pull/572) [`ef617c8`](https://github.com/zitadel/nextgen/commit/ef617c87f0cfbb9497afb385d3d573d2fa3d4fa2) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Wrap Session CreateSession and ExchangeSession multi-write paths in withTransaction.

- [#572](https://github.com/zitadel/nextgen/pull/572) [`ef617c8`](https://github.com/zitadel/nextgen/commit/ef617c87f0cfbb9497afb385d3d573d2fa3d4fa2) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate Session repository to storage v2 SessionStatements.

- [#571](https://github.com/zitadel/nextgen/pull/571) [`01361c3`](https://github.com/zitadel/nextgen/commit/01361c31d5cda5ab0e4d881c300da7567d22eb36) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate team membership persistence from the v1 repository to typed storage v2 statements.

- [#567](https://github.com/zitadel/nextgen/pull/567) [`a40c7d1`](https://github.com/zitadel/nextgen/commit/a40c7d10f2a250ab044eb2de0967ec086c002e11) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate team storage from the v1 TeamRepository to v2 TeamStatements (postgres and spanner).

- [#567](https://github.com/zitadel/nextgen/pull/567) [`a40c7d1`](https://github.com/zitadel/nextgen/commit/a40c7d10f2a250ab044eb2de0967ec086c002e11) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Wrap multi-write team deactivate statements in a dialect transaction.

- [#568](https://github.com/zitadel/nextgen/pull/568) [`70ccb39`](https://github.com/zitadel/nextgen/commit/70ccb3921adcf2b7c58eccef894ddb0611fa59b8) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add TokenStatements storage v2 API for PostgreSQL and Spanner.

- [#578](https://github.com/zitadel/nextgen/pull/578) [`0377731`](https://github.com/zitadel/nextgen/commit/0377731a788c42f99404fa73b5c2e5b710870da7) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate user passkey persistence from the v1 repository to storage v2 statements (PostgreSQL and Spanner) with filter-based Get/List/Update/Delete.

- [#577](https://github.com/zitadel/nextgen/pull/577) [`45ef2cc`](https://github.com/zitadel/nextgen/commit/45ef2ccd692cd592b01e8dad2bbbf95a67d9c8a0) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate user password persistence from the v1 repository to storage v2 statements (PostgreSQL and Spanner) with filter-based Get/List/Update/Delete and upsert Set.

- [#576](https://github.com/zitadel/nextgen/pull/576) [`85d9e67`](https://github.com/zitadel/nextgen/commit/85d9e6730bd749a685548e45fc3b1afe5a545dee) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Add UserRecoveryCodesStatements storage v2 API for PostgreSQL and Spanner.

- [#642](https://github.com/zitadel/nextgen/pull/642) [`4c3a3ce`](https://github.com/zitadel/nextgen/commit/4c3a3ceccfbad8bebfb3c97fcf86de5dfa7d71e4) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Reshape UserTOTPStatements to filter-based Get/List/Update/Delete (1:1 with former repository).

- [#575](https://github.com/zitadel/nextgen/pull/575) [`e313d92`](https://github.com/zitadel/nextgen/commit/e313d92ab8b289c1947273dbe1befc3551c6f8b3) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate UserTOTP storage to UserTOTPStatements for PostgreSQL and Spanner.

- [#574](https://github.com/zitadel/nextgen/pull/574) [`3f86dcd`](https://github.com/zitadel/nextgen/commit/3f86dcdee48c5ed1a50529ccca93f97809549265) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Make multi-write UserStatements (create/deactivate/delete) atomic via withTransaction.

- [#574](https://github.com/zitadel/nextgen/pull/574) [`3f86dcd`](https://github.com/zitadel/nextgen/commit/3f86dcdee48c5ed1a50529ccca93f97809549265) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Migrate User EAV storage to UserStatements (ADR 008) for PostgreSQL and Spanner.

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

- [#287](https://github.com/zitadel/nextgen/pull/287) [`5decdd7`](https://github.com/zitadel/nextgen/commit/5decdd7cfb05beca7994ed7202548dc4915e2a59) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Align user/team lifecycle storage with ADR 024: separate lifecycle ownership from team membership.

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

- [#525](https://github.com/zitadel/nextgen/pull/525) [`363482e`](https://github.com/zitadel/nextgen/commit/363482e27c88ac96c9a2b48c880e5caa5a4dcf65) Thanks [@fforootd](https://github.com/fforootd)! - Every engine-emitted step error is now a localizable `error.*` catalog
  key — no `auth_attempt.*` literals leak into the login UI anymore.
  Rejected passkey proofs emit `error.passkey_invalid` (assertion) and
  `error.passkey_registration_invalid` (attestation), translated in every
  builtin locale; rejected password submissions emit the existing
  `error.invalid_credentials`, which the login component routes inline to
  the password field. The `step.error` contract docs now describe the
  `error.*` catalog plus verbatim outcome tokens (e.g. `user_not_found`)
  instead of citing `auth_attempt.*` diagnostics.

## 0.1.0-alpha.16

### Minor Changes

- [#462](https://github.com/zitadel/nextgen/pull/462) [`99395d1`](https://github.com/zitadel/nextgen/commit/99395d1ae038643bc664033281f4c9999e675975) Thanks [@wim07101993](https://github.com/wim07101993)! - Add project list and patch endpoints to the API.

- [#524](https://github.com/zitadel/nextgen/pull/524) [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19) Thanks [@fforootd](https://github.com/fforootd)! - `GET /sessions/me` now returns the signed-in user's `name` and `email` alongside `user_id`, hydrated from the conventional user-schema attributes (`name`, or `given_name` + `family_name`, and `email`). Signed-in surfaces such as `<zitadel-session>` render the human-readable identity instead of the raw user ID; both fields stay absent for anonymous sessions and schemas without those properties.

### Patch Changes

- [#522](https://github.com/zitadel/nextgen/pull/522) [`9de949d`](https://github.com/zitadel/nextgen/commit/9de949d8e9376a63da5dccc23044cdf40264123f) Thanks [@livio-a](https://github.com/livio-a)! - Align request logging with ADR 030: expected 4xx responses log at `Warn` with `error_code` (parsed from the wire envelope only), 5xx at `Error`, and raw response bodies are no longer written to logs.

- [#495](https://github.com/zitadel/nextgen/pull/495) [`e4d55d2`](https://github.com/zitadel/nextgen/commit/e4d55d22c64d28a19597718417af6447a66a5852) Thanks [@fforootd](https://github.com/fforootd)! - Fix the duplicate "Continue with passkey" button: flow responses no longer embed a stale copy of the default login template. The login widget renders the up-to-date template bundled with `@zitadel/components`, which also brings checkbox/select field rendering and the empty-subtitle guard to real flows. A tenant-provided `branding.liquid_template` still takes precedence.

- [#526](https://github.com/zitadel/nextgen/pull/526) [`62a7982`](https://github.com/zitadel/nextgen/commit/62a79824e9574eaad1f478ef3b6d51badb4d1355) Thanks [@wim07101993](https://github.com/wim07101993)! - Default password/secret hashing is now `argon2id` (RFC 9106 second recommended
  option: `time=3`, `memory=64 MiB`, `threads=4`) instead of bcrypt, per ADR 029.
  Bcrypt and legacy algorithms (scrypt, pbkdf2, sha2, md5, md5salted, phpass,
  drupal7, argon2) stay registered as verifiers, so pre-existing hashes keep
  validating and are transparently rehashed to argon2id on the next successful
  verification. Configure `password_hasher.hasher.algorithm` (and
  `password_hasher.verifiers`) to override — e.g. set `bcrypt` with `cost: 10` to
  keep the previous behavior.

- [#521](https://github.com/zitadel/nextgen/pull/521) [`e4809a3`](https://github.com/zitadel/nextgen/commit/e4809a30d21ae9ca400e58d2ccbb7078c2d3efff) Thanks [@livio-a](https://github.com/livio-a)! - Implement ADR 030 error-reporting foundation: `internal/errreport` capture toggles, `domain.Error` refinements (`Unwrap`, message-only `Error()`, structured `LogValue` with `Origin`), and instrumentation wiring for location/stack/GCP reporting.

- [#524](https://github.com/zitadel/nextgen/pull/524) [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19) Thanks [@fforootd](https://github.com/fforootd)! - Flow field validation errors now travel as localisation keys instead of
  developer strings: `step.error` carries `error.<field>_<rule>` per violation
  ("; "-joined, format spelled `_invalid` to match the catalog), and the login
  components localise them — catalog-known keys render inline on their field,
  unknown fields resolve through new generic `error.field_<rule>` fallbacks
  interpolated with the step's field label (en/de/it). A key routed inline whose
  field is not on the step downgrades to a visible banner message instead of
  disappearing. Users see "Please enter a valid email" instead of
  "flow field email: format".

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

- [#497](https://github.com/zitadel/nextgen/pull/497) [`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87) Thanks [@fforootd](https://github.com/fforootd)! - The passkey origin-allowlist rejection now names the allowed origins (e.g. `origin "http://127.0.0.1:3000" is not allowed for this project (allowed: http://localhost:3000)`), and `<zitadel-login>` surfaces the server's error message instead of a generic "returned 400". `@zitadel/api` exports the new `apiErrorMessage` helper for extracting the server error envelope from an `ApiError`.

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

- [#492](https://github.com/zitadel/nextgen/pull/492) [`75b61e1`](https://github.com/zitadel/nextgen/commit/75b61e1f431bdd91f6e97dce4a87d51cd9d8a152) Thanks [@fforootd](https://github.com/fforootd)! - Model the `__nextgen_session` cookie as an OpenAPI security scheme
  (`nextgenSession`) on `GET /sessions/me`, `DELETE /sessions/me`, and
  `GET /users/me` instead of a required cookie parameter. Credential absence is
  now a security failure by construction, and a cookie that fails token
  verification returns `401 auth.unauthorized` (previously `401
sess.token_invalid`), matching the missing-cookie case.

- [#516](https://github.com/zitadel/nextgen/pull/516) [`85f5044`](https://github.com/zitadel/nextgen/commit/85f504491a10f0b41b99c123e91df1f41c2d5763) Thanks [@fforootd](https://github.com/fforootd)! - Setup and status guidance now tracks where you are in the journey. The
  `zitadel setup` terminal box ends on the verify mission (install, start,
  register → sign out → sign in) plus a single breadcrumb to `zitadel status`
  and the README's Zitadel section, instead of listing customize/publish steps
  before the first login. The `--json` envelope keeps the complete
  `next_actions`/`next_commands` for agents. `zitadel status` asks the platform
  whether the project has users yet: none → verify-login guidance, some → the
  customize (.zitadel/schemas/, .zitadel/flows/) and plan/apply publish steps;
  when the server is unreachable it keeps the lifecycle-only output.
  `next_commands` is staged in lockstep: before the first proven login it
  offers `plan` and withholds `apply`.

  The server implements `GET /users` (previously generated-but-unimplemented,
  returning 500): bearer-scoped to the token's project — the exact call shape
  of the status probe — returning attribute-hydrated users with a stable
  creation-ordered `offset`/`limit` window (spec defaults limit 20, max 100).
  The staged status therefore works against a real runtime, not only the
  api-mock.

## 0.1.0-alpha.15

### Patch Changes

- [#488](https://github.com/zitadel/nextgen/pull/488) [`6e4a11a`](https://github.com/zitadel/nextgen/commit/6e4a11a7cd07587a51362d751fcc0320b00a4301) Thanks [@fforootd](https://github.com/fforootd)! - Unauthenticated requests to cookie-secured endpoints (`GET`/`DELETE /sessions/me`, `GET /users/me`) now return `401` with the stable code `auth.unauthorized` instead of `400 req.invalid`, matching the documented OpenAPI contract. API error responses no longer serialize internal diagnostics (`parent`, `location`) into `details`, and security errors return a normalized message instead of raw framework text.

## 0.1.0-alpha.14

### Minor Changes

- [#341](https://github.com/zitadel/nextgen/pull/341) [`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007) Thanks [@fforootd](https://github.com/fforootd)! - Scaffold editable schema and flow config from shared local defaults, add project default seeding control, and seed sync state so plan is idempotent immediately after setup.

### Patch Changes

- [#456](https://github.com/zitadel/nextgen/pull/456) [`eedc8fe`](https://github.com/zitadel/nextgen/commit/eedc8fe94a850fb2c7173c0b782bcae9d30817a1) Thanks [@wim07101993](https://github.com/wim07101993)! - Add schema correlation via `objectType`: schemas now persist this field, and
  `GET /schemas` can filter by `objectType`.

- [#434](https://github.com/zitadel/nextgen/pull/434) [`ddc0c13`](https://github.com/zitadel/nextgen/commit/ddc0c1323ac7eac7332344931fe7c077857f70dc) Thanks [@vitorbari](https://github.com/vitorbari)! - Fix passkey signup silently dropping every collected user attribute except the identifier. The passkey-register now routes user creation through `UserService`.

- [#453](https://github.com/zitadel/nextgen/pull/453) [`54dcc87`](https://github.com/zitadel/nextgen/commit/54dcc87084dd2d2b8314d08221354683bae64c6b) Thanks [@vitorbari](https://github.com/vitorbari)! - Add back navigation to interactive flows. The engine injects a `back` action on rendered step responses when there's a step to return to, and clears the back stack past irreversible mutations (user creation, passkey registration) and at flow termination.

## 0.1.0-alpha.13

### Patch Changes

- [#411](https://github.com/zitadel/nextgen/pull/411) [`720e526`](https://github.com/zitadel/nextgen/commit/720e526f0f29181b1ae5824dee18cf57b10bea3f) Thanks [@vitorbari](https://github.com/vitorbari)! - Drop the `x-password` user-property annotation. The flow engine sources the password challenge from the reserved `x-auth-methods#password` field name combined with `x-auth-methods.password.enabled` at the schema root (introduced in [#400](https://github.com/zitadel/nextgen/issues/400)); `x-password` is no longer read by any code path. Removed from the `user-property.json` meta-schema and the CLI's generated `password` preset; comments and docs updated to match.

- [#417](https://github.com/zitadel/nextgen/pull/417) [`b574f3a`](https://github.com/zitadel/nextgen/commit/b574f3a6e6122439fadd6f971b73a61b8554f293) Thanks [@fforootd](https://github.com/fforootd)! - Label passkey registrations with collected identifiers and request discoverable credentials while keeping WebAuthn user handles opaque.

## 0.1.0-alpha.12

### Patch Changes

- [#336](https://github.com/zitadel/nextgen/pull/336) [`f6279a0`](https://github.com/zitadel/nextgen/commit/f6279a0bac51447533a4a33eb33479b792558783) Thanks [@vitorbari](https://github.com/vitorbari)! - Fix flow engine: identifier outcomes (`user_not_found`, `user_already_exists`) now flip `CurrentPurpose` consistently across every dispatch path (including the passkey-issue path) and only when the routing transition is actually taken, preventing a phantom mode switch when no matching transition is wired.

- [#365](https://github.com/zitadel/nextgen/pull/365) [`9b05b82`](https://github.com/zitadel/nextgen/commit/9b05b82c3e7546ad3c4ebd4a025a991da499abf8) Thanks [@vitorbari](https://github.com/vitorbari)! - Fix flow engine: identifier dispatch now re-runs `SubmitIdentifier` on every request and drops any in-flight ceremony when the resolved user changes. This unblocks a passkey-login failure where two users sharing a browser session could not both authenticate without a refresh — the previous user's id stayed cached in flow state and short-circuited the lookup for the next attempt.

- [#403](https://github.com/zitadel/nextgen/pull/403) [`2b2cfd5`](https://github.com/zitadel/nextgen/commit/2b2cfd58f63d564c96fdc582c07e874297a5229c) Thanks [@vitorbari](https://github.com/vitorbari)! - Fix flow API: select-typed step fields now include their `validation.enum` in the response. The API mapper was dropping the resolver-derived enum, so clients rendering a `select` had no option values to display.

- [#400](https://github.com/zitadel/nextgen/pull/400) [`e5150f3`](https://github.com/zitadel/nextgen/commit/e5150f30dfc2b24230fa698bb99baeceb2841d00) Thanks [@wim07101993](https://github.com/wim07101993)! - Credentials are no longer modeled as user-schema properties — flow definitions reference them through `x-auth-methods` instead. A password field in a flow step is now `"x-auth-methods#password"`, sourced from the schema's `x-auth-methods` keyword, rather than a `password` user property carrying `x-password: true`.

- [#376](https://github.com/zitadel/nextgen/pull/376) [`5d18103`](https://github.com/zitadel/nextgen/commit/5d18103e677d31a5b9b7c93ea164bef53b3e6e96) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Fix the embedded hosted-login shell to call the Flow API on the same origin at `/flow`.

## 0.1.0-alpha.11

## 0.1.0-alpha.10

## 0.1.0-alpha.9

### Patch Changes

- [#325](https://github.com/zitadel/nextgen/pull/325) [`ae99992`](https://github.com/zitadel/nextgen/commit/ae999926df674eb7ca777e0273789b8f58f83a19) Thanks [@fforootd](https://github.com/fforootd)! - Forward normal shutdown signals from the npm server wrapper to the packaged Zitadel binary.

## 0.1.0-alpha.8

### Patch Changes

- [#319](https://github.com/zitadel/nextgen/pull/319) [`0547b8c`](https://github.com/zitadel/nextgen/commit/0547b8c397b1016e199fa16f0b208a7115720806) Thanks [@fforootd](https://github.com/fforootd)! - Cut a fresh alpha package train with the embedded UI release build fix.

## 0.1.0-alpha.7

### Patch Changes

- [#317](https://github.com/zitadel/nextgen/pull/317) [`0bacdf2`](https://github.com/zitadel/nextgen/commit/0bacdf23226a1e90c37f09b3cac245e1cf917091) Thanks [@fforootd](https://github.com/fforootd)! - Cut a fresh alpha package train after the release automation fixes.

## 0.1.0-alpha.6

### Minor Changes

- [#305](https://github.com/zitadel/nextgen/pull/305) [`2cf813e`](https://github.com/zitadel/nextgen/commit/2cf813e62d2d76346536911e3e4ccfe390fb3583) Thanks [@fforootd](https://github.com/fforootd)! - Publish the Zitadel server binary to npm through a wrapper package and platform-specific binary packages.
