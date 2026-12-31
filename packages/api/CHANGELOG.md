# @zitadel/api

## 0.12.0

### Minor Changes

- [#4131](https://github.com/zitadel/nextgen/pull/4131) [`e36e817`](https://github.com/zitadel/nextgen/commit/e36e817581ce49b6bcb7d9ab6ff13554a15267e7) - A signed-in user can add a passkey to their own account with `createMyPasskeyRegistration` and `completeMyPasskeyRegistration`, after verifying with one of their passkeys, or with their password when they have none. The `Origin` header is required, and a user whose schema does not enable passkeys is refused with `user.passkeys_not_enabled`.

- [`4d6a8d3`](https://github.com/zitadel/nextgen/commit/4d6a8d3ba588d743bc8b6d049fa836ea15f5c62e) - Finishes renaming identity providers to connections. `publishConnection` takes its document under `connection` instead of `idp`, and a release bundle lists connections under `connections` instead of `idps`, as does the Terraform `zitadel_release` resource. New connections get `conn_` ids, their revisions `connrev_` and identity links `connlink_`; connections created before keep their `idp_` ids. The events are `connection.created`, `connection.updated` and `connection.identity_link.created`, on entity types `connection` and `identity_link`; the scopes are `connection.read` and `connection.write`; the error codes are `conn.*`, such as `conn.not_found` and `conn.issuer_taken`, the prefix of the ids, as `app.*` is for applications. Delegations name their connection in `connection_id` instead of `idp_id`, also as the filter field, and a delegation a new revision ends is revoked with the reason `connection_revised`. Search answers a connection with the type `connection`. The connection meta-schema is `connection.json`. The CLI keeps connections in `.zitadel/connections/` instead of `.zitadel/idps/`: move an existing project's files there. A release's pointer kind stays `idp`, and `idp_hint` keeps its name, since other OAuth servers use it.

- [#4118](https://github.com/zitadel/nextgen/pull/4118) [`3436717`](https://github.com/zitadel/nextgen/commit/34367179e4b3ed64da9959ef485e9ea8f544bd19) - Renames the API's identity providers to connections, the name the CLI already uses. `/projects/{project_id}/idps` is now `/projects/{project_id}/connections`, with `/connections/query`, `/connections/{connection_id}`, `/connections/{connection_id}/revisions` and `/connections/revisions/{revision_id}`, and the platform's `/platform/idps` is `/platform/connections`. The operations are `publishConnection`, `queryConnections`, `getConnection`, `listConnectionRevisions` and `getConnectionRevision`, with their `Platform` twins, and so are the MCP tools, now in the `connections` tool set. `queryConnections` lists its page under `connections`. The old paths and names are gone, with no aliases.

- [#3769](https://github.com/zitadel/nextgen/pull/3769) [`bb668c6`](https://github.com/zitadel/nextgen/commit/bb668c6e147a2267d01557012565cdb0905a8755) - The API's OpenAPI document lists each operation's errors under the HTTP status code the server answers them with. It leaves out errors an operation can never return and includes every error a deployment or a flow returns. The responses themselves do not change.
  
  **Breaking:** in the Go client (`go.zitadel.com/zitadel/v5`), each documented status of an operation has its own response type, such as `GetProjectNotFound`, holding one variant per error code that status can carry. Statuses every operation shares have shared types, such as `UnauthorizedResponse`. Update type switches to the new types, and read the error from the variant (`res.(*api.GetProjectNotFound).ProjNotFound.Code`) instead of from the response. A status an operation does not document now comes back as the call's `err`, an `*api.ErrorDetailsStatusCode` with the status and the error body, instead of as `res`. The 429 response of getFlowStep and submitFlowStep is now `*FlowTooManyRequestsHeaders` instead of `*TooManyRequestsHeaders`. The `ClientdocInvalid`, `ClientdocNotAdmitted`, `ClientdocUnavailable` and `AuthreqCodeNotIssued` types are gone.

- [#4026](https://github.com/zitadel/nextgen/pull/4026) [`336688f`](https://github.com/zitadel/nextgen/commit/336688f0f678a88907aac93cb510625744ed5042) - A failed API call now throws a class that says what happened. `ApiError` is still the base, so code that catches it keeps working. Each HTTP status code has its own class, such as `HttpNotFoundError`, under `HttpClientError` or `HttpServerError`. Each error code the API documents has a class under its status, such as `ProjNotFoundError` from `@zitadel/api/generated/errors`. A code answered with two statuses has one class under the class the two share.
  
  **Breaking:** the `name` of a thrown error is the name of its status class, such as `HttpNotFoundError`, and no longer `ApiError`. Match with `instanceof ApiError` instead.

- [#4225](https://github.com/zitadel/nextgen/pull/4225) [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62) - An app can now draw its own login, in any language, and leave the rest to Zitadel. Three new calls from your server do it: `createSignIn` signs a person in with a password or a passkey, `verifySignIn` sends a further proof such as the second factor, and `createSignUp` creates the account and signs its owner in. Each answer says whether the person is signed in and what they can do next, so requiring a second factor later needs no change in your app. No stored login flow is needed. See [Sign in](https://preview.zitadel.com/docs/reference/api/sign-in).
  
  The sign-up policy has a new setting `open`: `false` refuses every sign-up, also one through a login flow or a provider such as Google. Its `challenge` also takes `turnstile`, your own Cloudflare Turnstile widget, which `createSignUp` checks with the secret key in the project's secret variable `TURNSTILE_SECRET_KEY`. A release that has both `turnstile` and a flow that signs people up is refused, because a flow cannot show the widget.
  
  When a project has no login flow and had none before, `zitadel deploy` no longer warns that its users cannot sign in. It still does for the users of a user schema that the release leaves out, because no login can sign them in.

- [#3814](https://github.com/zitadel/nextgen/pull/3814) [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da) - `POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enforced`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. A sign-in now evaluates `authentication`: with `"mfa_enforced": true` it completes only with a password and a passkey, or with a passkey that verified the user. Otherwise a login flow stays on its step with `error.unmet_authentication_requirements`, which `<zitadel-login>` shows as a text, and `createAuthAttemptHandoff` returns `409` with `att.unmet_authentication_requirements`, also for an attempt that steps up a session. Such an authentication attempt lists in `required_factors` the methods that would complete it. A sign-in follows the policy of the release it started under. A session answers an authorization request without a sign-in only when its checks meet the `authentication` policy of the release that serves the request. Otherwise the user gets the sign-in step and no code is issued, a `prompt=none` request gets `error=login_required`, the server does not end the session, and it records a `policy.evaluate.denied` event with the operation `auth.attempt.hand_off`. A token refresh and a session read do not evaluate `authentication` yet, and no enrollment evaluates `factor_enrollment`, so its settings have no effect. `POST /policies/evaluate` and `zitadel policy test` accept the `authentication` policy: a request or a case in `.zitadel/policies/authentication.test.json` names an `operation` and states the completed checks in `facts.completed_factors`, and with `"mfa_enforced": true` it is refused with the violation `mfa` unless the checks prove two factor types. A refusal for `auth.attempt.hand_off` also has the `code` `att.unmet_authentication_requirements` when the checks hold a password, a passkey or an external sign-in. With `"mfa_enforced": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.

- [#4305](https://github.com/zitadel/nextgen/pull/4305) [`e780be6`](https://github.com/zitadel/nextgen/commit/e780be6dcd24c6b00463c024a64918dc0fe55e84) - A project can be deleted with [`deleteProject`](https://preview.zitadel.com/docs/reference/api/projects), by its admin or with its project secret. It answers `202`: the project, its secrets and its tokens stop working at once, and its data is removed in the background. This cannot be undone. A person's token needs the new `project.delete` scope. Event sinks receive `project.deleted`.

- [#4051](https://github.com/zitadel/nextgen/pull/4051) [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783) - A signed-in person removes one of their passkeys with `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` (`deleteMyPasskey`), proven by an auth attempt that verifies another of their passkeys (`auth_attempt_id`) or by a sign-in in the last 15 minutes. Their only passkey cannot be removed (`att.unmet_authentication_requirements`), and the removal ends their other sessions, their sign-ins in progress and their personal access tokens.
  
  An administrator removes a passkey of a user with `DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}` (`deleteUserPasskey`, scope `user.write`). It may be the last passkey. On the platform project it takes a platform admin's own console session, signed in within the last 15 minutes, and a token is refused. The removal ends all of the user's sessions, their sign-ins in progress and their personal access tokens. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).

- [#4193](https://github.com/zitadel/nextgen/pull/4193) [`5c0775b`](https://github.com/zitadel/nextgen/commit/5c0775bbeb813323d2f397e6b098eded1c1e0a27) - The SDKs and `<zitadel-login>` now share one check for a path on the site, so a path that could lead to another host cannot reach a redirect. A space or a non-ASCII character in a path option is percent-encoded, and `signIn()` drops a `next` parameter that its `redirectTo` carries itself.
  
  **Breaking:** `signIn()` refuses a `loginPath` or `redirectTo` with a control character, and a `loginPath` with an empty, `.` or `..` segment. The `loginPath`, `redirectTo` and `basePath` options of the middleware and the route guards refuse such segments too, plain or percent-encoded, such as `/auth//login` or `/app/./home`: change those paths to ones without them. `sameOriginPath` is no longer exported from `@zitadel/sdk-core/session`.

- [#4319](https://github.com/zitadel/nextgen/pull/4319) [`2a41d17`](https://github.com/zitadel/nextgen/commit/2a41d1779104d93e411901ff957f06762bab99ca) - A sign-in step now leaves out a provider's `template` when its connection has none, instead of sending an empty string. `<zitadel-login>` still shows such a provider as a text-only button.
  
  **Breaking:** `template` is optional on each entry of a flow step's `sso_providers`. A client that reads it must handle its absence; in the Go client it is an `OptString`.

- [#4242](https://github.com/zitadel/nextgen/pull/4242) [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8) - A user who signed in only at an external provider can now add a passkey in a login flow only when the provider reports, in `auth_time`, that the user authenticated during that sign-in. Otherwise `<zitadel-login>` sends the user to the provider again with `max_age=0`, and shows the passkey step again after the return. See https://preview.zitadel.com/docs/guides/social-sign-in#add-a-passkey-after-a-provider-sign-in.
  
  **Breaking:** a user of a provider that returns no `auth_time` can no longer add a passkey after a provider-only sign-in. The step returns `error.unmet_authentication_requirements`, and the event `auth.factor.passkey.enrollment_refused` has the reason `external_sign_in_not_recent`. `submitFlowStep` accepts `return_target` on any action, and a client that drives flows itself sends it with `passkey_register` to get the `sso-redirect` step.

- [#4112](https://github.com/zitadel/nextgen/pull/4112) [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67) - The password state a person reads (`getMyPasswordState`) and an administrator reads (`getUserPasswordState`) answers `enabled`, which says whether password sign-in is on, as the project's newest primary deployment turns it on. A UI hides its password section when it is `false`. A project with no primary deployment, or whose newest primary deployment has a revoked or missing release, reads it as `true`.

- [#4014](https://github.com/zitadel/nextgen/pull/4014) [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b) - The platform is never a project that a client names. `@zitadel/api` and the Go client now have the platform's operations as methods of their own, such as `queryPlatformUsers` beside `queryUsers` and `getMyPlatformUser` for the person signed in. Each operation records the project operation it stands for (`platformOf`). The console's screens for the platform are the root's, at `/users` and `/teams` with no `?project=`. A customer's project is always named, as in `/users?project=proj_…`. `zitadel api` calls the platform's own operations as you. `search` still takes the folder's project secret and searches that project. The CLI manages the platform's teams with `zitadel platform team member add|rm` and `zitadel platform team role get|set|rm`.
  
  **Breaking:** `PLATFORM_PROJECT_ID` and `platformPath` (`@zitadel/api/runtime/platform`) are removed. In Go, `api.PlatformProjectID` and `api.PlatformClient` are removed. Call the platform's own method instead, such as `getMyPlatformUser`. `GET /platform/users/me/projects` no longer takes `exclude_platform`, because it never lists the platform. `zitadel api getMyUser` and the other operations that read a project's own signed-in user are refused for you, with a hint to the platform's own operation, such as `getMyPlatformUser`. Response bodies still carry the platform's id where a resource names its project.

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

- [#4202](https://github.com/zitadel/nextgen/pull/4202) [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68) - Add `accountName`, `flowPurpose` and `teamId` to `signIn()`, the server `ensureAuthenticated()`, the `signedIn()` route guards and `<zitadel-login>`, to pre-fill the sign-in field, open a screen such as `register`, and scope the sign-in to a team; see [the SDK docs](https://zitadel.com/docs/sdks/react).

- [#4112](https://github.com/zitadel/nextgen/pull/4112) [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67) - The identity links a person lists (`listMyIdentityLinks`, `GET /projects/{project_id}/users/me/identity_links`) and a user's identity links (`listUserIdentityLinks`) carry `connection_name`, the identity provider's display name such as `Google`, so a person sees the provider instead of its ID. The consents a person lists (`listMyConsents`) carry `client_name`, such as `Support assistant`: the client's name, or the application's when the client has none. Both names come from the revision the project's live release pins, and from the newest revision when the release pins none. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).

- [#4156](https://github.com/zitadel/nextgen/pull/4156) [`04817e8`](https://github.com/zitadel/nextgen/commit/04817e8b96c4c87eb4042205f863e2c58954a5f3) - A signed-in person can now remove one of their own external sign-in links with `DELETE /users/me/identity_links/{identity_link_id}`, and a removal that would leave them with no other way to sign in is refused with `409 user.last_sign_in_method`.

- [#3732](https://github.com/zitadel/nextgen/pull/3732) [`e47c2cc`](https://github.com/zitadel/nextgen/commit/e47c2cc117ff814875b9091d0ade1d53bd3b24be) - `POST /users` takes a new query parameter, `lifecycle_owner_team_id`, which creates the user under that team's lifecycle: the team owns the account, the user is an active member of it, and deactivating the team deactivates the user. Until now every user the API created was self-owned. The team must be active, and a `team_id` beside it must name the same team, or the request answers `400 user.invalid`. In the deployment's platform project only an operator creates such a user; other callers are answered `403 user.permission_denied` with the reason `operators_only`. The `user.created` event carries `lifecycle_owner_team_id` for a user created this way. No operation changes the owner of an existing user.

### Patch Changes

- [#3831](https://github.com/zitadel/nextgen/pull/3831) [`c54f478`](https://github.com/zitadel/nextgen/commit/c54f478d5461fc7788ad07acef745f64b7cbc8c8) - `POST /users?team_id=` now refuses a deactivated team with `400 user.invalid`. Adding a member at the same moment as the team or the user is deactivated, or the user is deleted, no longer leaves an active membership behind. The bootstrap user import now refuses a user file that names a deactivated team.

- [#4116](https://github.com/zitadel/nextgen/pull/4116) [`b9ac9c2`](https://github.com/zitadel/nextgen/commit/b9ac9c24416b7eb5d553709099693ec4ffd9d05c) - Renames the CLI's sign-in commands. `zitadel auth-method sso enable --provider google` is now `zitadel connection add google`, and `zitadel auth-method sso disable --provider google` is `zitadel connection remove google`: the provider is the command's argument. Any other OpenID Connect provider is `connection add oidc` (it was `--provider custom`). `zitadel auth-method password|passkey enable|disable` is now `zitadel sign-in password|passkey enable|disable`, and `zitadel idp list|get|create` is `zitadel connection list|get|create`. The old names are gone, with no aliases.

- [#4080](https://github.com/zitadel/nextgen/pull/4080) [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426) - The docs, the READMEs and the `zitadel-cli` skill name every operation by the path the server serves since the project moved into the path: `/projects/{project_id}/…` for a project's operations and `/platform/…` for the platform's own, such as personal access tokens. The quickstart's and the API reference's `curl` examples, the personal access token guide and the SDK proxy page called paths that now answer `404`.
  
  `zitadel api --help` shows a path that exists (`/projects/proj_…/users/user_…/teams`) and says a path names its project. A `404` with `req.not_found` from `@zitadel/api` now says the client and the server are likely different versions, in either direction: an app on an SDK released before this change calls paths the server has moved.

- [#4287](https://github.com/zitadel/nextgen/pull/4287) [`0b9ffc5`](https://github.com/zitadel/nextgen/commit/0b9ffc5afffb3673ea771a87fd7e662bcd1134b6) - The server reads at most 4 MiB of a request's body, and the API answers a longer one with `413 req.too_large`, which `@zitadel/api` throws as a `ReqTooLargeError`.

- [#3695](https://github.com/zitadel/nextgen/pull/3695) [`03b40ae`](https://github.com/zitadel/nextgen/commit/03b40ae22d783d15f26a149eefa471472bbed675) - A sign-in or sign-out made with the components in one tab now updates the session elements and the SDK session hooks such as `useSession` in the site's other open tabs, which fire a `zitadel-session-changed` event on `document`.

## 0.11.0

### Minor Changes

- [#3494](https://github.com/zitadel/nextgen/pull/3494) [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802) - With `oauth.enabled`, the management API takes an access token the platform project's issuer signed for a person, as a bearer. The person acts with the grants their Console session has, on the operations a Console session may call, and the token's scopes are a ceiling on them: an operation that names a scope the token was not issued with answers `403` with the new error code `auth.scope_insufficient`, which those operations now list. The token ends when the person's session does. The platform project's issuer signs such a token for an authorization request that names the API with `resource` (RFC 8707), by the API's URL or the MCP endpoint's, with the scopes of the API it asks for: a resource the issuer has no API for answers `invalid_target`, and a scope the API does not define `invalid_scope`. `project.read` on such a token covers the reads of the project that name `project.write`. Through `search` it finds only the types whose read scope it also carries, such as `user.read` for users, and is refused with `auth.scope_insufficient` on any other. The invitation operations name the grant scopes in place of `project.write`, since an invitation ends in a grant: `grant.create` to create one, `grant.read` to read and `grant.delete` to cancel, with `user.read` for `expand=inviter`, and a replace with `replaces_invitation_id` needs `grant.delete` as well, plus `grant.read` when it sends no `metadata`; a project secret is unaffected, as its `project.write` covers every scope. An `expand` that reads another resource needs that resource's scope on such a token: `user.read` for a grant's `principal`, an invitation's `inviter` and a schema's `in_use`, `schema.read` for a flow definition's `user_schema`. A person's own reads take such a token too, each under the read scope of what it returns: `GET /users/me` and its `password`, `passkeys` and `identity_links` with `user.read`, `/users/me/projects` with `project.read`, `/users/me/teams` with `team.read` and `/users/me/schema` with `schema.read`; a project secret is answered on them as before. The new `GET /users/me/sessions` lists a person's own sessions, with the IP address and user agent each began with, to their session cookie or to such a token with `session.read`. The MCP endpoint shows such a token the tools its scopes cover, takes a token issued for the endpoint itself, which the API takes on the endpoint's calls only, and serves its protected-resource metadata (RFC 9728) at `/.well-known/oauth-protected-resource/api/v1/mcp`, named in the challenge of a `401`. Its instructions tell an agent signed in as a person to start with `getMyUser`, then `listMyProjects`.
  
  **Breaking:** in the Go client, the `403` of those seven `/users/me` reads is now an error with a `Code`, `sess.project_mismatch` or `auth.scope_insufficient` (`GetMyUserForbidden`, `ListMyProjectsForbidden` and so on, or `ErrorDetails`), in place of `SessProjectMismatch`. Switch on its `Code`.

- [#3645](https://github.com/zitadel/nextgen/pull/3645) [`c7a1464`](https://github.com/zitadel/nextgen/commit/c7a14645bda95407cde681a05495dd6f06b66c46) - `POST /projects` (`createProject`) takes a person's token, an access token issued for them or one of their personal access tokens, with the `project.write` scope. The project is then owned from the start by the person's personal team in the platform project, as a claim would attach it, and the answer names that team in the new optional `team_id`. A person without an active personal team is refused with `claim.no_personal_team` or `claim.personal_team_not_active`, and a token without `project.write` with `auth.scope_insufficient`. Without a credential the request is answered as before, with an unowned project to claim, and a project secret still counts as no credential. Through the MCP endpoint, `createProject` is now a tool for a person's token with `project.write`, its arguments read from the spec as every tool's are, and is not shown to a project secret.
  
  `updateMyUser` (`PATCH /users/me`) takes a person's token with `user.write`, and `lookupInvitation`, `acceptInvitation` and `rejectInvitation` take one with `grant.read`, `grant.create` and `grant.create`, as the person's session does. Each is now an MCP tool for a person's token with that scope. A project secret is still refused on all four.

- [#3480](https://github.com/zitadel/nextgen/pull/3480) [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab) - `createDeployment` (`POST /deployments`) is marked destructive in the OpenAPI document, as `rollbackDeployment` already was: both replace what a project serves. `@zitadel/api`'s `destructiveOperations` lists it, the server's MCP endpoint asks the person at the client before it sends one, and `zitadel api createDeployment` asks first too, so without a terminal it needs `--force`. `zitadel deploy`, `zitadel deployment create` and `zitadel preview` are unchanged: they already ask on their own terms.
  
  `setUserPassword` (`PUT /users/{user_id}/password`) is marked destructive as well: the password it replaces cannot be put back, and whoever sets one can sign in as that user. The MCP endpoint asks before it sends one, and so does `zitadel api setUserPassword`, which without a terminal now needs `--force`.

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Each login flow keeps its state in a cookie of its own, `_zflow_{flow_id}`, in place of the one `_zflow` per host, so two sign-ins in one browser no longer end each other. A response whose flow `id` changed, after a pivot or a pop, moves the cookie to the new `id` and deletes the old one. A browser keeps the cookies of at most three flows: `POST /flows` deletes the oldest flow cookies the request carried beyond that, which ends those flows. `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit` no longer declare a `_zflow` cookie parameter, so the generated clients lose it: a client that is not a browser sends back the `_zflow_{flow_id}` cookie the last response set. Without it, `GET /flows/{flow_id}` answers `404` with `flow.not_found` and a submit answers `401` with `flow.cookie_invalid`. The operations name the cookie in a new spec extension, `x-zitadel-cookie`, which the `operations` export of `@zitadel/api` carries as `cookie`, and from which the CLI still refuses to call them. `<zitadel-login>` starts a new flow when the one in the URL answers `404` or `410`, and `@zitadel/testing`'s `seedSession` carries the per-flow cookie.

- [#3499](https://github.com/zitadel/nextgen/pull/3499) [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77) - A server can name the hosts whose OAuth clients it admits without registration: set `oauth.client_document_hosts` (`NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`), for example to `claude.ai,chatgpt.com`. A client document on any other host is never fetched, and a client whose host leaves the list is refused its next refresh. The list is the new `auth.client.admit` [policy](https://preview.zitadel.com/docs/concepts/policies), which `zitadel policy test` evaluates too.

- [#3488](https://github.com/zitadel/nextgen/pull/3488) [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade) - The platform project's OAuth issuer serves a client that presents the URL of its client ID metadata document as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do: no registration and no secret. The [consent step](https://preview.zitadel.com/docs/reference/api/flows/createFlow) shows who publishes the client's name. Set `oauth.client_documents` (`NEXTGEN_OAUTH_CLIENT_DOCUMENTS`) to `false` to admit registered clients only.
  
  **Breaking:** the authorization endpoint's error redirects now carry `iss` (RFC 9207), and the metadata advertises it: a client that compares the whole redirect URL must accept the parameter.

- [#3495](https://github.com/zitadel/nextgen/pull/3495) [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805) - The OAuth server issues refresh tokens: a client whose `grant_types` list `refresh_token` asks for `offline_access`, the consent screen shows it, and the token endpoint answers `grant_type=refresh_token` with a new access token and the refresh token that replaces the old one. The `auth.token.issued` and `auth.token.revoked` events of a refresh grant name its client in `client_id`. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth).
  
  **Breaking:** the token endpoint refuses a `resource` that is not the one the authorization request named, with `invalid_target`; it ignored the parameter before, so send the same value in both requests or leave it out of the token request. Its response now carries `scope` whenever the request was granted one. The `reason` of an `auth.request.exchange.failed` event has a new value, `resource_mismatch`.

- [#3574](https://github.com/zitadel/nextgen/pull/3574) [`b53ae42`](https://github.com/zitadel/nextgen/commit/b53ae42692160c55de0206b39dfe3f4dde4242de) - The OAuth server remembers a person's consent for 90 days: a client on the web is not asked again for scopes the person answered, unless it names one that returns a credential, a client on the person's device is asked each time with their last answer ticked, and `listMyConsents` and `revokeMyConsent` list and end a person's consents. `oauth.consent_skip` (`NEXTGEN_OAUTH_CONSENT_SKIP`, on by default) turns the skip off, so every client is asked with the person's last answer ticked; the hosted cloud runs with it off until people can revoke a consent from the Console. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth#what-your-users-are-asked).

- [#3494](https://github.com/zitadel/nextgen/pull/3494) [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802) - A sign-in now answers an OAuth authorization request: [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow) with `auth_request_id` ends in a redirect to the client with its code, and asks the person for consent first when the client is not the project's own. `<zitadel-login>` reads the request from the page's `auth_request` parameter and renders the consent step with the new `<zl-consent>` atom, which the built-in and the ejectable templates place; a template that leaves it out gets it back before its first button. The person chooses which scopes to grant: reading starts ticked, every change and delete takes a deliberate tick, and the client gets a token for the chosen scopes only. The scopes are in a section per access (view, create and change, delete), each closed to one line: a checkbox that grants all of it, how many of its scopes are granted, and a button that opens them. A login UI of your own names the grant in the `accept` submission's `fields.scopes`; when the request asks for an API's scopes, an accept that grants none of them, or leaves `fields.scopes` out, is refused with `400 flow.consent_scopes_invalid`. Word your API's scopes in your app's `locales` (`consent.scope.<scope>`).
  
  **Breaking:** a flow definition can no longer name a step `consent` or `account_choice`: the server inserts those steps itself, and the server, the meta-schema and the config validator refuse a definition that uses either name, so rename the step. `createFlow` now refuses an `auth_request_id` unless the browser holds the cookie the authorization endpoint set for that request and sends the request from the issuer's origin; it answers `400` with the new error code `flow.auth_request_invalid`.

- [#3480](https://github.com/zitadel/nextgen/pull/3480) [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab) - The OpenAPI document marks three facts on its operations, so a client can tell them without guessing from a method or a name: `x-zitadel-read-only` on a `POST` that changes nothing (a query, the search, a policy evaluation), `x-zitadel-plane: app` on an operation an application's backend calls while a user signs in, and `x-zitadel-returns-secret` on one whose response carries a credential. `@zitadel/api/generated/operations` carries them as `readOnly`, `plane` and `returnsSecret`.
  
  Eight operations whose summary still named an earlier operation name now open with the verb of their `operationId`: `deleteGrant` is "Delete a grant", `listVariables` and `listDeploymentVariables` are "List …", `setVariables` is "Set a project's variables", `createProjectClaim` is "Create a project claim", `publishIdp` and `publishApplication` are "Publish …", and `search` is "Search resources", since it searches the resources of projects and not the projects.

- [#3646](https://github.com/zitadel/nextgen/pull/3646) [`a969077`](https://github.com/zitadel/nextgen/commit/a969077fb9a5551c32f14e2fb028d422717604ec) - A person's token, an access token issued for them or one of their personal access tokens, now reaches the operations only a project secret could call, each at the role its handler asks: `querySessions`, `getSession`, `revokeSession`, `listProjectPreviews`, `removeProjectPreview`, `listDeploymentVariables`, `setVariables`, `deleteVariable`, `publishSchema`, `publishFlowDefinition`, `publishBranding`, `publishPolicy`, `publishIdp`, `listIdpRevisions`, `publishApplication`, `rotateApplicationClientSecret`, `createRelease`, `buildRelease`, `setUserPassword` and `deactivateTeam`. Each is an MCP tool for a person's token with its scope. `setUserPassword` now takes the new `user.set_password` scope instead of `user.write`. On the reserved platform project, a person writes its sign-in configuration (schemas, flows, branding, policies, variables, releases, identity providers, applications) only as a platform operator; where the configuration names no operator, no person writes it, and `revokeRelease` there, which a platform admin's session could call before, is refused too. A consent no longer remembers `user.set_password` or `variable.write`, the scopes of the operations that take a secret; their MCP tools say so, and the question an MCP client is asked before `setUserPassword` leaves the password out. `buildRelease` with a person's token now checks the kinds a bundle writes against the token's scopes, where it refused every non-empty bundle; a client asking for every scope the MCP endpoint lists now gets `oauth_settings.write` too, so it can build a release with OAuth settings. Every operation a person's token can call now lists `auth.scope_insufficient` among its errors. `createProjectClaim`, `getProjectClaimStatus` and `queryProjects` stay with the project secret.

- [#3563](https://github.com/zitadel/nextgen/pull/3563) [`348f144`](https://github.com/zitadel/nextgen/commit/348f1445634d18785ee025ee801fc326dcd8aece) - With `personal_access_tokens.enabled` (`NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED`, off by default; off, the operations answer `501` and no `zpat_` bearer is taken), a person who signs in to the Console can create personal access tokens for a CI job or an agent with no person at the keyboard: `createMyPersonalAccessToken` (`POST /users/me/personal_access_tokens`), `listMyPersonalAccessTokens` and `revokeMyPersonalAccessToken`. A token reads `zpat_…`; send it as `Authorization: Bearer <token>` to the management API or the MCP endpoint. It acts as the person who created it, on the operations an access token issued for them reaches, and its `scopes` cap what their grants allow on each call, so an operation that names a scope it lacks answers `403` `auth.scope_insufficient`. `expires_at` is required, at most 90 days away, and cannot be extended, and a person holds at most 50 that have not expired; the token also stops working when it is revoked, when its owner's password is set, while its owner is not active, and when its owner is deleted. Create one from a Console session that signed in within the last 15 minutes (later it answers `403` `tkn.pat_sign_in_required`), or with an access token that carries the new scope `personal_access_token.create`, which the consent step never ticks for you: the token then holds no scope that access token lacks, and its record names the client that created it. A personal access token never creates another. The server stores only the SHA-256 of the token's secret, and shows the token once. Its events name the person as actor (`human`), the token as `token_id` and `pat_shared` as `delegation_type`; `auth.token.issued` gains `type` and `expires_at` for it ([Give an agent a personal access token](https://preview.zitadel.com/docs/guides/personal-access-tokens)).
  
  **Setting a person's password ends their personal access tokens.** `setUserPassword` ends every token of that person that has not expired, so one created by someone who got into the account does not outlive the new password. A CI job or an agent that uses one answers `401` from its next call: create a new token for it after a password change. No session or access token from before the set creates one either, until the person signs in again. One `auth.token.revoked` event records it, with `reason` `password_set` and the `count` of tokens that ended.

- [#3490](https://github.com/zitadel/nextgen/pull/3490) [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3) - `configureZitadel()` dispatches a `zitadel-configured` event on `document` the first time it stores a configuration, exported as `ZITADEL_CONFIGURED_EVENT`. The session store reads again on it, so a page that subscribes before configuring itself moves from the `session.no_project` error to its real answer. A sign-in or sign-out that lands while a read is running now starts a new read instead of taking the earlier one's answer, and `settled()` and `refresh()` keep the store alive until their answer arrives, even with nothing subscribed.

### Patch Changes

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - The authorization endpoint keeps what a request asks of the sign-in: its `prompt` values, its `max_age` (`prompt=login` is a `max_age` of 0) and its `login_hint`. It ignores a `prompt` value it does not know, and a `login_hint` longer than 254 bytes or with a NUL. `POST /flows` checks the `auth_request_id` before it picks a flow definition, so the request shapes the flow: `prompt=create` starts the project's registration in place of `purpose`, in the definition `flow_definition_name` names or else the one the audience picks, and signs the user in as `purpose` says when the project has no registration; `login_hint` pre-fills the identifier field. `hint.login_name` now pre-fills that field too, as it never did before, and a request's `login_hint` takes its place. `hint.login_name` is now at most 254 characters; a longer one is refused with `400`. Neither is submitted for the user. A first-party client's `prompt=consent` gets the consent step instead of `unauthorized_client`.

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Every response of a flow started with `auth_request_id` names the client that asks in a new `client` field: its `client_id`, its `application_id` when it belongs to an application, its name, the host of its redirect URI, the host of its metadata document for a client nobody registered, and `first_party`. A page can say what the user signs in to. The request's application now picks the flow definition by `audience.app_ids` in place of the page's `hint.app_id`, and a request whose client is gone is refused when the flow starts, with `flow.auth_request_invalid`.

- [#3486](https://github.com/zitadel/nextgen/pull/3486) [`019709f`](https://github.com/zitadel/nextgen/commit/019709fd90e1cfe8d51ebde3573985c8c57afa27) - The grant operations name the scopes the permission catalog gives them in the OpenAPI document, `grant.create` on `createGrant`, `grant.read` on `getGrant` and `queryGrants`, and `grant.delete` on `deleteGrant`, where they named the project's scopes; a full project secret still covers every operation.

## 0.10.0

### Minor Changes

- [#3392](https://github.com/zitadel/nextgen/pull/3392) [`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b) - Every `@zitadel/api` request now takes its settings from one immutable `ZitadelClient`, so two clients on a page, such as an app's own and the sign-in widget's, can no longer leak a timeout, abort signal or token into each other's requests.
  
  **Breaking:** every generated operation takes its client as the first argument (`getProject(client, projectId)`), and calling one without it does not compile. `createZitadelClient(options)` is replaced by `createZitadelApi(new ZitadelClient({ baseUrl, token }))`, which binds every operation to one client. `pagedFunctions[name].withToken` takes and returns the generated function's full arguments, its client first. `getApi(project)` still binds every operation to the project's client, and `getClient(project)` returns that client. `setProxyPath`, `getProxyPath`, `getApiBaseUrl`, `setRequestPolicy`, `createApi` and the `@zitadel/api/runtime/auth` entry (`setApiAuthToken`, `setApiCsrfToken`, `setApiCsrfRejectionHandler` and their getters) are removed, and so is `CSRF_HEADER` from `@zitadel/api/runtime/fetch`: the client knows nothing of CSRF, and an app that needs the header passes its own `fetch` to the client. A client's `onRequest` runs before every request with a `ZitadelRequest` (the operation's name, URL and request), and stops the request by throwing. The generated `get…Url` builders are no longer exported; call the operation, which builds its own URL. `getApi(project)`, in `@zitadel/api/config` and re-exported by `@zitadel/sdk-core`, therefore no longer carries them, and it gains a `client` property holding the `ZitadelClient` every operation runs against. In `@zitadel/testing`, `ConnectedZitadel.api` and the seeding helpers take the bound `ZitadelApi` type, which `@zitadel/api/client` no longer calls `ZitadelClient`.

- [#3300](https://github.com/zitadel/nextgen/pull/3300) [`938e678`](https://github.com/zitadel/nextgen/commit/938e6787b788e8a61dae7b88ffde01f6e7a57cc1) - `GET /projects/{project_id}/admins` is removed; list a project's admins with [`GET /projects/{project_id}/members?relation=admin`](https://preview.zitadel.com/docs/reference/api/projects/listProjectMembers).
  
  **Breaking:** calls to `/projects/{project_id}/admins` and the `listProjectAdmins` client method no longer exist. Call `listProjectMembers` with `relation=admin`: it returns the same people, under `members`, each with `relation` and `sources`.

- [#3321](https://github.com/zitadel/nextgen/pull/3321) [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb) - Every SDK now has a warning-free API reference that documents each export, prop, event and option, and exports the same names for the same things. Each framework SDK also exports the widgets of its UI SDK from a `./components` entry, so an app imports everything for its framework from one package. The Angular components use signal inputs and outputs.
  
  **Breaking:** the names that carried the alpha codename now say Zitadel: `createNextgenHandle`, `createNextgenOnRequest`, `createNextgenRequestMiddleware`, `createNextgenMiddleware` and `nextgenMiddleware` are `createZitadelHandle`, `createZitadelOnRequest`, `createZitadelRequestMiddleware`, `createZitadelMiddleware` and `zitadelMiddleware`; `NextgenSession` is `ZitadelAuthSession`; `NextgenMiddlewareOptions` is `ZitadelMiddlewareOptions`; `NextgenProvider` is `ZitadelProvider`; `NextgenHandle` is `ZitadelHandle`; in TanStack Start `NextgenRequestOptions`, `NextgenRequestDecision` and `handleNextgenRequest` are `ZitadelRequestOptions`, `ZitadelRequestResult` and `handleZitadelRequest`; the `nextgenAuth` key on `event.locals`, `event.context` and the Qwik shared map is `zitadelAuth`; the internal header is `x-zitadel-auth-token`; the Qwik Router route file is `plugin@zitadel.ts`; and the Nuxt module key and variables are `zitadel` and `NUXT_ZITADEL_*`, `useState("nextgen-auth")` is `useState("zitadel-auth")`, and `runtimeConfig.public.nextgenProxyPath`, `nextgenApiBase` and `NUXT_PUBLIC_NEXTGEN_*` are `zitadelProxyPath`, `zitadelApiBase` and `NUXT_PUBLIC_ZITADEL_*`. A Nuxt app that keeps any old Nuxt name now fails to build or to start instead of losing its `protectedRoutes`. The legacy `__nextgen_session` cookie is no longer handled; the server already refuses that name. The `/__nextgen` proxy path is unchanged. Also: `@zitadel/sdk-tanstack-start/react` is `@zitadel/sdk-tanstack-start/components`; the Angular classes lose their `Component` suffix and need Angular 19 or newer (`zitadel setup` now refuses Angular 17 and 18); their inputs are read-only signals (`input()`), so code that assigned an input directly (`component.project = value`) must bind it in a template or call `setInput`, and code that read it as a plain value reads `component.project()`; `ZitadelLoginProps` and its siblings are one type per widget, and in Angular they are the inputs only; the flow types come from `@zitadel/sdk-core` (`ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`) instead of the generated client; every UI SDK no longer re-exports `ZitadelLoginConfig`, `ZitadelLogoutConfig`, `ZitadelSessionConfig`, the `*Handlers` types, `ZitadelNavigationDetail` or the wrapper attribute types (`ZitadelWidgetAttributes`, `WithZitadelWidgetAttributes`, `Zitadel*ReactProps` and `Zitadel*SvelteProps`); the config, handler and navigation types are in `@zitadel/sdk-core/types`; the `./components` entry of `@zitadel/sdk-tanstack-start` no longer re-exports the session, event and widget-name types; and the helper types `ZitadelWidgetName`, `ZitadelWidgetTag`, `ZitadelStandardAttributeName`, `ZitadelStandardAttributes`, `ZitadelStandardAttributeProps` and the `Zitadel*EventMap` interfaces are no longer exported. The `getSession` option type of `@zitadel/sdk-next` is the `@zitadel/sdk-core` type, which is not a breaking change. Angular's `configureZitadel` is now the shared one, which registers the project once and returns the first handle if it is called again with different values. Every exported type of every SDK now carries the `Zitadel` prefix, so it no longer collides with the types of an app or of an auth library. The most visible renames are `AuthResult` to `ZitadelAuthResult`, `AuthState` to `ZitadelAuthState`, `UnauthState` to `ZitadelUnauthState`, `ClientAuthResult` to `ZitadelClientAuthResult`, `ClientSession` to `ZitadelClientSession`, `AuthOptions` to `ZitadelAuthOptions`, `ProxyHandler` to `ZitadelProxyHandler` and `SessionStore` to `ZitadelSessionStore`.
  
  **Breaking in `@zitadel/components`:** a login flow navigates only to an `http` or `https` URL, so a custom-scheme `redirect_uri` such as `myapp://callback` now fails instead of navigating; `ZitadelFlowStep` is now `name`, `purpose`, `notice` and `error`, so code that reads `step.redirect_url` or `step.fields` fails to compile; `ZitadelRuntimeInput` is `ZitadelRuntimeOptions`; and the sanitiser removes every `on*` attribute, also from `zl-*` elements.
  
  **Behavior:** the login redirect of `@zitadel/sdk-qwik-router` is an absolute URL like the other server SDKs, a proxied redirect keeps a path that starts with several slashes on the origin of the app, and the proxy sends the project secret only on a handoff exchange that the browser marks `Sec-Fetch-Site: same-origin`, or, from an older browser that sends no such header, with an `Origin` that names the host of the app, so a page on another site can no longer sign a visitor in as someone else through the proxy. The Nuxt settings `protectedRoutes`, `ignoredRoutes`, `allowedAlgorithms`, `allowedTokenTypes` and `audience` also accept a comma-separated string. Also: an empty `url` or `projectSecret` now counts as unset in every server SDK and falls back to the next source, `projectSecret` is an option of every server SDK except the Nuxt module, and `protectedRoutes` also matches the percent-decoded path, so `/%61dmin` is protected like `/admin`.
  
  **Breaking in `@zitadel/sdk-core`:** `requiresProjectSecret` takes the request headers as a third argument, `validateOpaqueSessionToken` is removed, `checkOpaqueSessionToken`, `serverSessionCookieName` and `sessionCookieName` take one options object, and `getSession` (also the one of `@zitadel/sdk-next`) throws a `ZitadelRuntimeError` with a `code` instead of a plain `Error`.
  
  **Upgrading:** rename these in your app, or scaffold it again; `zitadel upgrade` does not rename them for you. `@zitadel/api` moves from the dependencies of the SDKs to their development dependencies, and no value export changed.

## 0.9.0

No changes in this release.

## 0.8.0

### Minor Changes

- [#2885](https://github.com/zitadel/nextgen/pull/2885) [`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c) - A release bundle's `oauth: { "enabled": true }` now takes effect: the server stores it as an OAuth settings revision, `GET /oauth_settings/{oauth_settings_id}` reads that revision back instead of answering 501, and every new revision is recorded as an `oauth_settings.created` event. On a server started with `oauth.enabled`, each primary origin the release is deployed to serves the project's RFC 8414 metadata at `/.well-known/oauth-authorization-server/oauth/<project_id>`. The console's release detail lists the pinned OAuth settings. The platform project's issuer follows `oauth.enabled` itself: the server's own platform release carries the OAuth settings, so a restart keeps them.
  
  OAuth stays on only while the deployed release carries `oauth`. `zitadel deploy` cannot send it yet and a new release does not copy it from the previous one, so deploying with the CLI turns a project's OAuth off, with no warning.

- [#2897](https://github.com/zitadel/nextgen/pull/2897) [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d) - The API reference now describes `GET /projects/{project_id}/members`, which lists everyone with a role on a project, with each person's strongest role and how they hold it, and an optional `relation` filter. It answers `501` until the list itself ships.

- [#2898](https://github.com/zitadel/nextgen/pull/2898) [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1) - The API now lists everyone with a role on a project. `GET /projects/{project_id}/members` lists each person once, with their strongest role (`viewer`, `editor` or `admin`) and every way they hold it: as an active member of the team that owns the project, which gives `admin`, through a grant to them, or through a grant to a team they belong to. Pass `relation` to list only people with at least that role; `relation=admin` gives the same people as `GET /projects/{project_id}/admins`. Expired grants and people who left a team are left out, and the list is ordered by user id and paginated with `page_token`.
  
  Both lists now show every member to every caller who may read them, with each team named. Before, a person whose access came only through a team the caller was not in was left out, so an admin added by a direct grant did not see the project's owners, and a project secret saw only people with a grant of their own. Like the authorization check, a direct user grant is listed only while that user is active.

## 0.7.0

### Minor Changes

- [#3063](https://github.com/zitadel/nextgen/pull/3063) [`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4) - `submitFlowStep` (`POST /flows/{flow_id}/submit`) is now documented to answer `400` with an error (`req.invalid`, `flow.invalid_action`, `flow.unsupported`) when it refuses a request before the step runs, as well as with the step and its `error` field. The generated clients now decode both shapes.
  
  **Breaking:** in the Go client, a submit's `200` is now `*api.FlowResponseHeaders` instead of `*api.SubmitFlowStepOK`. Its `400` is `*api.SubmitFlowStepBadRequestHeaders`, whose `Response` holds either the step (`GetFlowResponse`) or the error (`GetErrorDetails`). In `@zitadel/api`, `SubmitFlowStep400` is now a union of the step and the error: check for `step` before reading it.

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

- [#3008](https://github.com/zitadel/nextgen/pull/3008) [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb) - The console no longer offers the platform project it signs in to as a project to choose: it is the root, with the projects beneath it. For someone who can act on it, such as a platform operator, the root's sidebar lists its screens beside Projects (Teams, Users, User schemas, Login flows, Branding, Deployments, Authentication and Events), and its Settings pages, General and Admins, head the root's Settings list. Everyone else sees Projects and Settings as before, without a project's screens in that list; choose a project to reach them. Projects, the project switcher and search leave the platform project out. Your own profile moves to the account menu, at `/account`.
  
  Writing the platform project's configuration now asks for its admin role, where another project asks for editor: adding an origin, building, creating or revoking a release, creating or rolling back a deployment, ending a preview, registering an application, and writing a variable, a schema, a flow definition, a policy, branding or an identity provider on it answer `403` with the resource's `permission_denied` to anyone granted less. A platform operator holds that role. Every other project is unchanged, including a project a self-hosted server pins with `platform.project_id`. `GET /users/me/projects` takes `exclude_platform` to leave the platform project out ([List my projects](https://preview.zitadel.com/docs/reference/api/projects)).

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

- [#2839](https://github.com/zitadel/nextgen/pull/2839) [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce) - `zitadel setup` now writes the sign-up policy, `.zitadel/policies/user.create.json`, beside the password policy. It names the challenge every password or passkey sign-up solves, Zitadel's built-in proof of work, which applies with or without the file. Deploy it like any [policy](https://preview.zitadel.com/docs/guides/deploy#policies); `POST /policies` and `zitadel policy test` take `user.create` too.

### Patch Changes

- [#3150](https://github.com/zitadel/nextgen/pull/3150) [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0) - Update dependencies to their latest minor and patch releases.

## 0.6.0

### Minor Changes

- [#2903](https://github.com/zitadel/nextgen/pull/2903) [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1) - The console's Projects list now reads newest first, so a project you just created heads the list instead of waiting behind `Load more`. `GET /users/me/projects` takes `order` (`desc` or `asc`, by `created_at`), and `listMyProjects()` in `@zitadel/api` accepts it; without it the list stays ordered by project ID. Send the same `order` with every `page_token`: a token used under another order is refused with `400`.

- [#2933](https://github.com/zitadel/nextgen/pull/2933) [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94) - `POST /releases/{id}/revoke` now says, for each origin in a `rel.in_use` refusal, whether it serves the release as a primary origin or a preview (`details.origins[].kind`), so a client can tell a deploy or rollback from removing the preview as the step that frees it.

- [#2936](https://github.com/zitadel/nextgen/pull/2936) [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401) - Find the users, teams and configuration of a project with one request. `POST /search` takes the text someone typed and the types to look for, and answers with references (`type`, `id`, `project_id`, `title`, `subtitle`), best match first. A user matches on the start of the value they carry as `identifier` or of a part of their display name, a team on part of its name, a user schema on its title or object type, a flow definition on its name, an identity provider on its slug or display name, and any of them by its `id`. `search()` in `@zitadel/api` calls it. The Console's search (⌘K) uses it: it now finds users, user schemas, login flows and identity providers of the selected project beside teams, and opens the Users list when there are more users than it shows. It also runs actions in the selected project (Add user, Add team, Copy project ID) and opens on what you last opened from it.

- [#2688](https://github.com/zitadel/nextgen/pull/2688) [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824) - Find a user by the start of the value they carry as `identifier`: `POST /users/query` and `zitadel users list --filter` accept `identifier` with the new `starts_with` operation, and the Console's Users list has a search field that uses it across every page. The match ignores case, is answered from an index, and returns the users ordered by identifier. A filter value containing a NUL byte or invalid UTF-8 now answers 400 on any text filter.

### Patch Changes

- [#2905](https://github.com/zitadel/nextgen/pull/2905) [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e) - A value the API spec refuses by pattern (an ID, a slug, a URL, a colour or a font stack) is now refused in plain words that say what a valid value looks like, in place of a raw regex.

## 0.5.0

### Minor Changes

- [#2613](https://github.com/zitadel/nextgen/pull/2613) [`7f2568d`](https://github.com/zitadel/nextgen/commit/7f2568d166800273f7aaa42a3e5a2c6fcb5d5cf0) - `@zitadel/api/runtime/paging` now exports one class, `Paging`: build one from a list's page readers, or with `Paging.byField()` from the names of its fields, then `walk()` its pages and `collect()` them.
  
  It replaces `pages()`, `nextToken()` and `itemsOf()`: use `new Paging({ items, next }).walk(fetch)`, `paging.next(page)` and `Paging.byField(field).items(page)`. A fetch function now also receives the page number as a second argument.
  
  A client function's `all()` no longer throws a `RangeError` on a very large page.

- [#2698](https://github.com/zitadel/nextgen/pull/2698) [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6) - `createZitadelClient` now takes a `userAgent`, which it sends on every request it makes. The CLI sets its own `User-Agent` through that option instead of replacing the process-wide undici dispatcher, so a request made by anything else in the process keeps the agent it chose.

- [#2568](https://github.com/zitadel/nextgen/pull/2568) [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99) - Every CLI command that deletes, revokes or rolls back something now asks first, and needs `--force` when nobody can be asked. When nobody can be asked and `--force` is missing, the command fails with `E_CONFIRMATION_REQUIRED` (exit 3) and puts the question it would have asked in `details.question`, so a coding agent asks the user before it runs the `--force` retry in `next_commands`. `@zitadel/api`'s operation list marks those operations with a new `destructive` field and a `destructiveOperations` list.
  
  **Breaking:** A destructive command refused for want of `--force` now fails with `E_CONFIRMATION_REQUIRED` instead of `E_VALIDATION`; the exit code stays 3. `zitadel api` now asks before an operation that deletes, revokes or rolls back, and refuses it without `--force` when non-interactive. `doctor --fix` asks before making a preview issuer origin primary; when non-interactive it skips that repair with a warning unless its new `--force` is passed. `setup --dev-port` asks before removing the app's previous origin; without `--force` in a non-interactive run it keeps the old origin and warns.

- [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a) - **Breaking:** `targets` on `POST /deployments` is `"primary"` or a list of preview URLs. `["primary"]`, which CLIs and test kits released before this send, still deploys to every primary origin until 1.0.0, and its answer carries a `Deprecation` header.
  
  **Breaking:** a `--dry-run --json` from `zitadel deploy` and `zitadel deployment create` prints `data.targets` as the request sends it: `"primary"`, not `["primary"]`.

- [#2533](https://github.com/zitadel/nextgen/pull/2533) [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db) - A login flow now chooses whether `<zitadel-login>` switches between sign-in and sign-up on its own, except on a step offering a provider that creates users, and `{ "purpose": "register" }` alone moves to another purpose. `zitadel deploy --dry-run` warns about a switch left out ([flows and schemas](https://preview.zitadel.com/docs/concepts/flows-and-schemas)).
  
  **Breaking:** a flow definition read back through the API (`GET` and list) leaves out a transition's `target` when the transition only names a `purpose`, and a client generated from an earlier API spec fails to read it because it requires `target`. Upgrade `@zitadel/api`, or regenerate your client from the new spec, before deploying a flow that uses the short form. A transition's `target` may no longer be `""`: leave it out instead.

### Patch Changes

- [#2627](https://github.com/zitadel/nextgen/pull/2627) [`1332c85`](https://github.com/zitadel/nextgen/commit/1332c85f4211617f19e1d49e02fa5f7c02e7223c) - The `@zitadel/api` JSDoc links to docs pages by full URL, on
  `https://preview.zitadel.com`, so they open from an editor. The OpenAPI
  document the docs serve at `/docs/openapi.json` links them on the host that
  served it.

- [#2454](https://github.com/zitadel/nextgen/pull/2454) [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b) - The API reference explains each operation for developers new to Zitadel: where
  each required ID comes from, what else a call changes, and how to recover from
  a refusal, in short sentences with consistent terms. An operation it names
  carries its method and path, such as `createRelease` (`POST /releases`). The `@zitadel/api` JSDoc
  and the `zitadel` CLI's flag help, which come from the same descriptions,
  follow.

- [#2693](https://github.com/zitadel/nextgen/pull/2693) [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede) - Update dependencies that have published security advisories. `@zitadel/cli` now
  requires `undici` 7.30.1 or later, which fixes TLS certificate validation being
  skipped, cache poisoning across redirects and several denial-of-service bugs.
  `@zitadel/cli`, `@zitadel/api` and `@zitadel/config` require `zod` 4.6.6 or
  later, which stops oversized collections from exhausting memory during
  validation. The console embedded in the server picks up the `seroval` and `zod`
  fixes.

## 0.4.0

### Minor Changes

- [#2527](https://github.com/zitadel/nextgen/pull/2527) [`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924) - Every paged list method of the [`@zitadel/api` client](https://preview.zitadel.com/docs/sdks/api-client) now has `items()`, `pages()` and `all()`, which follow the cursor for you, and `createZitadelClient` takes `onResponse` and `onError` hooks; `@zitadel/api/client` exports `pagedFunctions`, each paged function's typed readers of a page's items and cursor and the arguments of its next page. The CLI no longer stops `--all`, the resource list commands or `zitadel api --paginate` when a server sends the same page cursor twice: that is a server bug, and the client trusts the paging contract. `deploy`, `preview`, `release create` and `setup`'s first deploy check the release body against the API's own schema before sending it, and name each field it refuses. `@zitadel/testing` no longer re-checks the ids the server answers its bootstrap and seeding with, and types `BootstrappedProject.previewSecret` as always present, as the server always issues one. `@zitadel/config`'s `getDefaultHumanUserSchema` is typed as the user schema document it returns, `$id` included, and exports that type as `UserSchemaDocument`; `getDefaultHumanUserSchemaBody` returns it without `$id`, as an inline schema in a release bundle must be.

- [#2357](https://github.com/zitadel/nextgen/pull/2357) [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954) - The server SDKs' `/__nextgen` proxies and the dev proxies `zitadel setup` writes for single-page apps now recognize the session calls under `/api/v1` as well as at their current paths, so sign-in keeps working once the API moves under `/api/v1`. `zitadel doctor` warns about a dev proxy an earlier `zitadel setup` wrote, and `zitadel doctor --fix` updates it. If you wrote your own production proxy for a single-page app, have it add the project secret to `POST /api/v1/sessions/exchange` as well as `POST /sessions/exchange`. `@zitadel/api` exports `API_PREFIX`, the path the API moves to.

- [#2359](https://github.com/zitadel/nextgen/pull/2359) [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a) - The SDKs, the login components, the console and the `zitadel` CLI now call the API under `/api/v1`, where the server serves it. `@zitadel/api`'s client puts `/api/v1` after the proxy path or server origin it is given, and keeps a single prefix when the origin already ends in it. `zitadel api` takes a path with or without the prefix and shows the full URL with it. A call the server knows no operation for now says the server may be older than the client.
  
  **Breaking:** clients from this release need a server that serves `/api/v1`, so upgrade a self-hosted server before the apps that call it. In a single-page app set up by an earlier `zitadel setup`, run `zitadel doctor --fix`: the dev proxy it wrote adds the project secret only to the old path of the session exchange, so sign-in fails until it is updated, and `zitadel doctor` now fails on it. A production proxy you wrote for a single-page app must add the project secret to `POST /api/v1/sessions/exchange`. Until 1.0.0 the server also answers every operation at its old path, with a `Deprecation` header.

- [#2398](https://github.com/zitadel/nextgen/pull/2398) [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10) - Deleting a user who is the last active member of a project's owning team now fails with `409 proj.last_owner` and changes nothing. The message names the projects and says to add another member to that team, then retry. `details.details.project_ids` lists the same ids. Admin grants stay freely revocable, suspending or deactivating a user is still allowed, and a project whose owning team already has no active member is left alone.

- [#2477](https://github.com/zitadel/nextgen/pull/2477) [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b) - `POST /teams/query` now accepts an omitted `project_id` and defaults to the credential's project, matching `POST /users/query`; explicit project IDs still use the existing authorization checks.

### Patch Changes

- [#2503](https://github.com/zitadel/nextgen/pull/2503) [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15) - Fix sign-in behind a compressing edge failing with "got no response" after a successful exchange: the SDK proxies no longer forward `content-encoding` for a body `fetch` has already decoded, nor the browser's `accept-encoding`. A response whose body cannot be read now fails as a `NetworkError` with reason `unreadable` and says which status arrived, instead of claiming the server never answered.

- [#2488](https://github.com/zitadel/nextgen/pull/2488) [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da) - The session cookie is now `__Host-zitadel_session`, which a browser accepts only from Zitadel's own host over https, so another site under the same domain can no longer plant a session. On `http://localhost` it is `zitadel_session`, so sign-in keeps working in Safari. An app's own, behind a server SDK or dev proxy, adds `_<project id>`.
  
  **Breaking:** every browser signs in again: cookies named `__nextgen_session` are no longer read. Update the server, the server SDKs, the CLI and `@zitadel/testing` together; an SDK from before this release keeps no session with this server, nor the other way round. In `@zitadel/testing`, `SESSION_COOKIE_NAME` is `__Host-zitadel_session`, and `sessionCookieName(projectId, url)` and the new `browserSessionCookieName(url)` name the cookies for the app's URL. `zitadel doctor` fails on the dev proxy of a single-page app set up before this release until `zitadel doctor --fix` updates it.

## 0.3.0

### Minor Changes

- [#2129](https://github.com/zitadel/nextgen/pull/2129) [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3) - `POST /users/query` can find the users still on an older revision of a schema. The new `schema_object_type` filter field matches the object type every revision of a schema shares, with `equals`, `not_equals` and `contains`, and `schema` now accepts `not_equals`, so `schema_object_type` `equals` a type together with `schema` `not_equals` its newest revision lists the users left to migrate. `zitadel users list --filter` accepts `schema_object_type`.

- [#2129](https://github.com/zitadel/nextgen/pull/2129) [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3) - `GET /schemas` accepts `expand=in_use`, which adds `metadata.in_use` to each listed revision: whether any user of the project is on it. The flag is absent unless asked for, and needs read on the whole project, plus `user.read` for a token. Users are now indexed by schema, so the check and the `schema` filter on `POST /users/query` no longer read every user of the project.

## 0.2.0

### Minor Changes

- [#1650](https://github.com/zitadel/nextgen/pull/1650) [`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341) - `zitadel origin add <pattern> --kind primary|preview`, `origin list` and `origin rm` manage the origins a project serves, with the project secret ([docs](https://preview.zitadel.com/docs/reference/cli/origin/add)). A primary origin is an exact URL, and a preview wildcard on a shared host needs a literal label of your own.

- [#2248](https://github.com/zitadel/nextgen/pull/2248) [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87) - The console's ⌘K search, Projects list and project switcher now find a project by name on the server, however many you can act on: `GET /users/me/projects` takes `name_contains`, and `listMyProjects()` in `@zitadel/api` accepts it. A project's Admins section no longer says your access comes from the owning team when it cannot tell.

- [#1852](https://github.com/zitadel/nextgen/pull/1852) [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d) - `POST /deployments/{deployment_id}/rollback` re-deploys an earlier primary deployment's release to every current primary origin, as a new deployment with `reason: rollback` ([docs](https://preview.zitadel.com/docs/reference/api/deployments/rollbackDeployment)). When nothing would change it answers `200` with the newest primary deployment, and `expected_deployment_id` guards against a racing deploy with `409` `dep.conflict`.

- [#2373](https://github.com/zitadel/nextgen/pull/2373) [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19) - `<zitadel-login>` now says why it switched between sign-in and sign-up by itself: an email without an account becomes a sign-up, with a note to fix a typo in the email field, and one with an account a sign-in; an identity provider sign-in without an account gets the same note. Flow API steps carry `purpose` and, after a switch, `notice`.
  
  **Upgrading a page or design from an earlier release:** a page that shows its own heading in place of the widget's should follow `step.purpose` from the `zitadel-flow-step` event, not step names, and a design ejected earlier shows the notice once its template renders `messages`, as the designs `zitadel branding eject` copies now do.

- [#2329](https://github.com/zitadel/nextgen/pull/2329) [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd) - `POST /releases/build` now takes operation policies under `policies`, each the body `POST /policies` takes, adds a revision only for a changed one and pins each; building them needs `policy.write` ([docs](https://preview.zitadel.com/docs/reference/api/releases/buildRelease)). A sign-in or sign-up applies the policy its release pins, none when it pins none, and the newest revision when no release resolves.

- [#1855](https://github.com/zitadel/nextgen/pull/1855) [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3) - `POST /deployments` now deploys a release to the preview URLs named in `targets`, each matching one of the project's preview patterns, and keeps each live for the request's `ttl`, an ISO-8601 duration of up to 365 days, or for 7 days ([docs](https://preview.zitadel.com/docs/reference/api/deployments/createDeployment)). A session exchange `ttl` too large to represent now answers `400` instead of wrapping around.

- [#1849](https://github.com/zitadel/nextgen/pull/1849) [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f) - `GET /projects/{project_id}/previews` lists the project's live previews, newest first, with their expiry, and `POST /projects/{project_id}/previews/remove` ends one at once. Removing a URL with no live preview answers `204` too. A removal that ends a preview is recorded in the audit stream as `preview.removed`.

- [#1508](https://github.com/zitadel/nextgen/pull/1508) [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02) - `GET /projects/{project_id}/admins` lists who can administer a project and how: through the team that owns it, an admin grant to them, or one to a team they belong to, as far as the caller may see ([docs](https://preview.zitadel.com/docs/reference/api/projects/listProjectAdmins)). `GET` and `PATCH /projects/{project_id}` now return `owning_team_id`, and the person who claimed a project during local setup is listed through its owning team.

- [#1651](https://github.com/zitadel/nextgen/pull/1651) [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3) - `zitadel deploy` replaces `plan` and `apply`: it builds `.zitadel/`, identity provider connections included, into one immutable release, shows its git diff against the live one, and makes it live on the project's primary origins ([guide](https://preview.zitadel.com/docs/guides/deploy)). New `release` and `deployment` commands, and their `@zitadel/api` operations, create, list, deploy, roll back and revoke releases directly; a rollback lists the revisions it restores.
  
  **Breaking:** `plan` and `apply` are removed. Use `deploy --dry-run` where you ran `plan`, and `deploy` where you ran `apply`. The generated `releases list` and `releases get` are now `release list` and `release get`, beside `release create` and `release revoke`. Add the origins your project serves with `origin add` before the first deploy — `deploy` needs at least one primary origin. A server refusal because of the state it holds (an HTTP 409) now fails every command with `E_CONFLICT` (exit 5) rather than `E_VALIDATION` (exit 3), and a target the project does not hold as an origin fails with `E_VALIDATION` rather than `E_AUTH`.
  
  **Upgrading a project set up with 0.1.0:** its app URL is registered as a preview origin only, so its first `deploy` fails with "The project has no primary origin to deploy to". Run `zitadel doctor --fix` once to make that URL primary, as `zitadel setup` now does; `zitadel doctor` warns about such a project, and `deploy` suggests the fix. To do it by hand, find the URL with `zitadel origin list`, remove it with `zitadel origin rm <url>`, add it back with `zitadel origin add <url> --kind primary`, then deploy. Adding it again without removing it fails, because the URL is already stored as a preview origin.

### Patch Changes

- [#2301](https://github.com/zitadel/nextgen/pull/2301) [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8) - The console's error screens now show the failed request's ID instead of the error code, so a support request can quote it, and `ApiError` from `@zitadel/api` carries it as `requestId`. A not-found screen names what is missing, such as "User not found", and leads back to its list; the others lead to Projects without the selected project.

## 0.1.0

### Minor Changes

- [#2187](https://github.com/zitadel/nextgen/pull/2187) [`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f) Thanks [@fforootd](https://github.com/fforootd)! - Add `zitadel api`, which calls any operation of the Zitadel API with your project's server and secret, including the ones no command covers yet. Name an operation by its `operationId` (`zitadel api queryUsers`) or its path (`zitadel api /users/query`), set query parameters and body fields with `-F name=value`, typed by the operation's schema, pass a whole body with `--input`, follow every page with `--paginate`, and preview the request as cURL with `--dry-run`. `zitadel api ls` lists the operations, and `--json` returns the response body as `data`. `@zitadel/api` exports the operations as data from `@zitadel/api/generated/operations`: each one's method, path, parameters, authentication and paging.

- [#1884](https://github.com/zitadel/nextgen/pull/1884) [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b) Thanks [@vitorbari](https://github.com/vitorbari)! - `GET /deployments/{deployment_id}` reads one deployment and `GET /deployments` lists them newest first, each with its `kind` and `status`. `origin` narrows the list to one origin, `live=true` lists what is served now, and `expand=release` embeds the release each deployment made live.

- [#1883](https://github.com/zitadel/nextgen/pull/1883) [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be deployed to a project's primary origins with `POST /deployments` and `targets: ["primary"]`, which covers every primary origin. Deploying the release that is already live answers `200` and writes nothing, and `expected_deployment_id` guards against racing another deploy with `409` `dep.conflict`.

- [#1886](https://github.com/zitadel/nextgen/pull/1886) [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557) Thanks [@peintnermax](https://github.com/peintnermax)! - `GET /users/{user_id}/password` reports when the user's current password was set (`set_at`), and leaves it out when the user has none. It never returns the password or its hash. It takes `user.read`, or a Console session with access to the user's project, and the generated client gains `getUserPasswordState`.

- [#2202](https://github.com/zitadel/nextgen/pull/2202) [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030) Thanks [@peintnermax](https://github.com/peintnermax)! - Add `GET /users/me/passkeys`, `GET /users/me/identity_links` and `GET /users/me/password`: the signed-in user's own passkeys, linked identity provider accounts and password state, readable with the session alone. Like the other `/users/me` reads they take an optional `project_id`, and refuse a session of another project with `403 sess.project_mismatch`. The `@zitadel/api` client gains `listMyPasskeys()`, `listMyIdentityLinks()` and `getMyPasswordState()`.

### Patch Changes

- [#2188](https://github.com/zitadel/nextgen/pull/2188) [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b) Thanks [@fforootd](https://github.com/fforootd)! - Declare the error codes that the branding, event, team, project-claim and health operations return. Their error response described only the generic `{ code, message }` shape, so the OpenAPI document and the API reference did not list which codes these 17 operations can send. Each now names its codes, like every other operation, and the `@zitadel/api` client gains a code-discriminated `<Operation>Default` type for each (for example `GetTeamDefault`) to branch on.

## 1.0.0-alpha.28

### Minor Changes

- [#1802](https://github.com/zitadel/nextgen/pull/1802) [`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab) Thanks [@peintnermax](https://github.com/peintnermax)! - Add `GET /users/me/schema` and `GET /users/me/teams`: the signed-in user's own schema and team roster, readable with the session alone. Every `/users/me` endpoint now answers a refused session with `401 auth.unauthorized`. The `@zitadel/api` client gains `getMyUserSchema()` and `listMyTeams()`.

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

## 1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#1811](https://github.com/zitadel/nextgen/pull/1811) [`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd) Thanks [@peintnermax](https://github.com/peintnermax)! - Add `GET /users/{user_id}/identity_links`, which lists the identity provider
  accounts linked to a user, oldest first and cursor-paged. Each entry carries
  the link's id, the connection id (`GET /idps/{id}` resolves it) and when the
  account was linked; the provider's subject and claims are never returned. It
  takes `user.read` or the console session. The generated `@zitadel/api` client
  gains `listUserIdentityLinks`.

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

- [#1677](https://github.com/zitadel/nextgen/pull/1677) [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Project create/get/query now return typed `origins` (`pattern` + `kind`) instead of `preview_origins`. Nested `POST /projects/{id}/origins` and `.../origins/remove` are available (server returns 501 until the origins service ships).

- [#1538](https://github.com/zitadel/nextgen/pull/1538) [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be) Thanks [@grvijayan](https://github.com/grvijayan)! - A step field can now carry `read_only`. On a step with `on_success: create_user_with_sso`, the engine sets it on a field prefilled from a unique claim the provider verified, because the submit refuses a changed value. `<zl-field>` gains a `readonly` attribute that renders the value read-only and still submits it, and the shipped login templates pass it through on text fields. A select field ignores `read_only`, as does a template that leaves it out, and the submit still refuses the change.

### Patch Changes

- [#1756](https://github.com/zitadel/nextgen/pull/1756) [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d) Thanks [@fforootd](https://github.com/fforootd)! - Installing `@zitadel/api`, directly or through the CLI or an SDK, no longer installs `@tanstack/react-query` and React. The package declared React Query as a required peer dependency although nothing in it uses React Query, so npm and pnpm installed both alongside it.

- [#1762](https://github.com/zitadel/nextgen/pull/1762) [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0) Thanks [@fforootd](https://github.com/fforootd)! - The API reference for `POST /sessions/exchange` now matches what the server answers when a handoff token cannot be exchanged — unknown, already exchanged, or expired: `400` with the code `sess.invalid_handoff_token`. It listed a `410 Gone` response that the server never sent; that response is removed, along with the `ExchangeHandoff410` and `ExchangeHandoff410Details` types in `@zitadel/api`. Code that waited for a `410` should check for the `sess.invalid_handoff_token` code instead.

- [#1845](https://github.com/zitadel/nextgen/pull/1845) [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596) Thanks [@fforootd](https://github.com/fforootd)! - Update dependencies that have published security advisories. The server picks
  up the HTTP/2 and gRPC denial-of-service fixes, the OpenTelemetry exporter fixes
  (the log exporter's TLS settings, endpoint URLs in logs) and the
  `golang.org/x/crypto` SSH fixes. `@zitadel/cli` now requires `undici` 7.29.1 or
  later and `@zitadel/components` DOMPurify 3.4.16 or later, and the optional
  `@faker-js/faker` peer of `@zitadel/api` moves to `^10.5.0`.

- [#1514](https://github.com/zitadel/nextgen/pull/1514) [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9) Thanks [@grvijayan](https://github.com/grvijayan)! - A step with `on_success: create_user_with_sso` now creates the user from a sign-in provider's identity. When `sso_user_not_found` routes an unlinked identity to this step, the step is prefilled with the provider's claims. Its submit creates the user from the submitted values and the claims the step does not show, links the provider account, and signs the user in. A password field on the step stores the password with the user. A claim that fails its property is left out. A changed unique value the provider verified is refused with `error.sso_verified_unique_value_changed`. A submitted unique value another user holds binds that user and routes `user_already_exists`. A taken value with no owner to bind gives `error.user_already_exists`. Values that fail the user schema only together give `error.sso_user_invalid`, and a required property the step does not collect gives `error.sso_user_cannot_be_created`. The login components translate the four new errors in English, German and Italian. The create flow and submit responses document more of the error codes they can return.

## 1.0.0-alpha.25

### Minor Changes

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

- [#1382](https://github.com/zitadel/nextgen/pull/1382) [`7897a77`](https://github.com/zitadel/nextgen/commit/7897a77cd7963591827bf1427574f0bb0b2df827) Thanks [@wim07101993](https://github.com/wim07101993)! - Passwords are now Unicode-normalized (NFC) before they are hashed or checked, so a user signs in with the same characters however their keyboard composed them. A password can be at most 64 characters, counted as Unicode characters rather than bytes, and is never truncated. Setting an empty or longer password fails with `user.password_empty` or `user.password_too_long` (400) instead of being accepted. Projects that hash with bcrypt also get `user.password_too_long` for a password over bcrypt's 72-byte limit, where they previously got a 500.

- [#1363](https://github.com/zitadel/nextgen/pull/1363) [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e) Thanks [@wim07101993](https://github.com/wim07101993)! - Remove `is_change_required` from `PUT /users/{user_id}/password`. It was stored but never enforced at login, so it had no effect. Requests that still send it are accepted and the field is ignored.

- [#1309](https://github.com/zitadel/nextgen/pull/1309) [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9) Thanks [@livio-a](https://github.com/livio-a)! - State-changing requests authenticated by the Console session cookie are now protected against cross-site request forgery. A cross-site browser request is refused with `403 auth.csrf_invalid`, and every such write except sign-out and the `POST …/query` reads must also send the session's token (from the new `GET /sessions/me/csrf`) in the `X-Zitadel-CSRF` header; the code is listed in each affected operation's default error responses. Requests made with a project secret are unaffected. The generated client adds the header automatically once `setApiCsrfToken` is set, and only to requests for the origin the token was issued for (the page's own by default). On a refusal it asks `setApiCsrfRejectionHandler` for a fresh token and retries once with it, so a write survives the session being renewed in another tab; an app returns no token when someone else is signed in now, and the write is then not retried. `zitadel setup` sends it when it claims a project for the local admin.

- [#1372](https://github.com/zitadel/nextgen/pull/1372) [`b208b0c`](https://github.com/zitadel/nextgen/commit/b208b0c7635b7c146c0fa7294ead08c92eba6cd2) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A sign-in provider account with no linked user can now get one automatically when the connection keeps `provisioning.creation` at `auto` (the default). The flow first checks whether one of the provider's unique details, such as the email, already belongs to a user. If it does, the flow binds that user and raises `user_already_exists`, the same outcome a typed registration collision raises, so the user signs in with a factor they already have; nothing is linked, and the provider's details are not kept. If that user belongs to another user schema than the flow's, the flow ends in `409` with `flow.restart_required` instead. If no user holds one, and the provider sent every required property of the user schema, with every required unique one verified, the flow creates the user and links the provider account in one step, then raises `sso_authenticated`. Otherwise the flow raises `sso_user_not_found` and keeps the provider's details, so a registration step can collect what is missing. When the step cannot route `user_already_exists` for a collision, or `sso_authenticated` for a new user, nothing is written and the step is shown again with `error.sso_unavailable`. The same applies when a collision bound on an earlier request reaches a step that cannot route `user_already_exists`. Known limitation: claim mapping fills top-level properties only, so a user schema with a required nested object always falls back to `sso_user_not_found`, and so does a schema that uses composition (`allOf`, `anyOf`, `oneOf`, `not`, `if`/`then`/`else`, `dependentRequired`, `dependentSchemas`) or a `$ref` at any depth, because only plain `required` lists are evaluated. Claims the connection maps for properties the user schema does not define are not stored. The events API gains `idp.identity_link.created`, raised when automatic creation links a provider account to the new user; its payload carries the connection id and the user id, never the provider subject or claims.

- [#1371](https://github.com/zitadel/nextgen/pull/1371) [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010) Thanks [@IAM-marco](https://github.com/IAM-marco)! - A flow now resolves the identity a sign-in provider returned. When the provider's account is already linked to a user, `GET /flow/{id}` signs that user in: the response carries the terminal step and the handoff token. When the connection sets `provisioning.creation` to `disabled` and the account has no user, the step is shown again with `error.sso_creation_disabled`. A step whose stored definition cannot route `sso_authenticated` (a definition written before validation refused it) is shown again with `error.sso_unavailable` instead. A provider account that belongs to a user the flow cannot continue with ends in `409` with `flow.restart_required`. So does a `GET /flow/{id}` or a submit on a flow whose auth attempt expired or was already handed off. Flow definitions refuse `purpose` or `action` on the `sso_authenticated` and `sso_user_not_found` transitions. `GET /flow/{id}` renews the flow cookie only when it resolved the provider's identity, clears it when the flow completes, and otherwise leaves it unchanged, so a reload cannot roll back a submit. Starting a flow, `GET /flow/{id}` and submit now answer with `Cache-Control: private, no-store`, because a step can carry the single-use handoff token. Sessions list a new `sso` factor method. Issuing a challenge (`POST /auth_attempts/{id}/challenges`) takes its own method enum, which leaves `sso` out: an SSO sign-in starts from a flow step. The SSO transition outcomes are renamed: `callback` is now `sso_authenticated` (required on a step that offers `sso_providers`) and `identity_unknown` is now `sso_user_not_found`. Rename these keys in your flow definitions. `user_already_exists` keeps its name and is shared with the typed collision.

### Patch Changes

- [#1456](https://github.com/zitadel/nextgen/pull/1456) [`3937a77`](https://github.com/zitadel/nextgen/commit/3937a7724380c0e59ff039e946053945a8e6475d) Thanks [@mridang](https://github.com/mridang)! - A platform request that gets no response is now reported reliably and can be cancelled.
  - `@zitadel/api`: the client throws a typed `NetworkError` (reason `unreachable` or `timeout`) when
    a request gets no response, alongside `ApiError` for a failing status. `createZitadelClient`
    takes an optional `signal` and `timeoutMs`; an aborted request rejects with the signal's reason.
  - `@zitadel/cli`: a refused, unresolvable or silent server reports `E_NETWORK` (exit 4) on every
    command, the same as a server answering 5xx; before, a failure worded differently by the fetch
    runtime fell through to `E_VALIDATION` (exit 3). Each request has a 30-second deadline, and
    Ctrl-C while one is waiting cancels it with the new `E_CANCELLED` (exit 130) instead of leaving
    the command hung behind a spinner.

## 1.0.0-alpha.24

### Minor Changes

- [#1215](https://github.com/zitadel/nextgen/pull/1215) [`91b1eb6`](https://github.com/zitadel/nextgen/commit/91b1eb653fc00633cf64e9d93c9edf73e3687933) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be deployed to environments over the API.

  `POST /deployments` makes a release live on an environment, atomically: when the call returns, the environment runs the named release and an immutable record of the act exists; on any failure nothing changes. Deploying, promoting and rolling back are all this call — `reason` says which, defaulting to `deploy`, and a promotion records the environment it came from. The record keeps ids and timestamp top-level; the why-and-who (`reason`, a free-form `message`, `source_environment_id`, `deployed_by`, `deployed_by_type`) rides in a `metadata` object, every field optional. Idempotent on the running release: deploying what the environment already runs changes nothing and answers `200` with the deployment that made it live, so a re-run of `zitadel deploy` on unchanged content is a no-op end to end. An optional `expected_current_deployment_id` guards against racing another deploy: a mismatch answers `409` carrying the actual current deployment and release.

  `GET /deployments` lists the log newest first — filtered to one environment, the first row is its current deployment — and `expand: ["release"]` embeds the release each deployment made live (requires `release.read`). `GET /deployments/{deployment_id}` reads one record. Environment reads now carry `current_deployment` alongside the identity, `null` until something is deployed.

  Every deployment is recorded in the audit stream as `deployment.created`, by ids rather than names, so the trail survives environment renames and deletes.

- [#1303](https://github.com/zitadel/nextgen/pull/1303) [`e61c854`](https://github.com/zitadel/nextgen/commit/e61c8545f06ce9ebe25e7f2e0d344cb6f8efb0d0) Thanks [@livio-a](https://github.com/livio-a)! - `POST /users/query` takes an optional `project_id`, so a Console session can list the users of the project it selected rather than only those of the project it signed in to. Without it, the credential's own project is listed, as before. In the generated client, `queryUsers` gains a `params` argument before the fetch options: move options passed second to the third argument.

- [#1305](https://github.com/zitadel/nextgen/pull/1305) [`f2e81dd`](https://github.com/zitadel/nextgen/commit/f2e81dd84af7e47c06c084365dea983ee59a305b) Thanks [@livio-a](https://github.com/livio-a)! - A Console session can open users, teams, schemas, login flows, and branding by id in any project it holds a grant on, not only in the project it signed in to. `GET /schemas/{id}` takes an optional `project_id`, because schema ids are unique per project only; without it an id that exists in several projects resolves in the caller's own project. Project secrets still resolve ids in their own project only.

### Patch Changes

- [#1288](https://github.com/zitadel/nextgen/pull/1288) [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45) Thanks [@mridang](https://github.com/mridang)! - Encode path parameters in the generated API client, so any id the API accepts can be fetched. Schema ids are the case that hit today: a schema's id is its `$id`, usually a URL such as `https://nextgen.com/api/schemas/default-human-user.json`. Sent raw, the `//` collapsed on a redirect and the request 404'd, so `zitadel schemas get <id>` failed for every URL id and the console's user list silently dropped its schema columns. `zitadel schemas get` also stops guessing what an id looks like: it used to read anything without `sch_` or `://` as an object type, which sent ids like `urn:example:human` down the wrong path. It now asks the server, and falls back to the object-type lookup only on a 404. Setup reconciliation and `apply`/`plan` schema fetches used to encode the id themselves to work around the same bug; that is gone, so the client encodes exactly once rather than sending `%25` for every delimiter.

## 1.0.0-alpha.23

### Major Changes

- [#1121](https://github.com/zitadel/nextgen/pull/1121) [`583a8ed`](https://github.com/zitadel/nextgen/commit/583a8ed0c6142539539eb6e082de8dbfe11a3246) Thanks [@grvijayan](https://github.com/grvijayan)! - Remove `PUT /flow_definitions/{id}` and `DELETE /flow_definitions/{id}`. A
  flow definition is an immutable revision: publish a new one with
  `POST /flow_definitions` to change it. Nothing emits `flowdef.updated` or
  `flowdef.deleted` any more; both stay in the events API so stored rows
  keep decoding.

### Minor Changes

- [#1241](https://github.com/zitadel/nextgen/pull/1241) [`f8c5a24`](https://github.com/zitadel/nextgen/commit/f8c5a24aa87015e722f2f6ecfb276b839d46f4de) Thanks [@wim07101993](https://github.com/wim07101993)! - Deleting a team that still owns a project is refused with `409 team.owns_project` instead of deactivating it and leaving the project without an owner. The `deleteTeam` contract carries the new status and error code.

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

- [#1217](https://github.com/zitadel/nextgen/pull/1217) [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea) Thanks [@grvijayan](https://github.com/grvijayan)! - The identity provider connection endpoints are now part of the API contract, and the generated clients carry them.

  `POST /idps` creates or revises a connection document. If the slug does not already exist, a new connection is created. If a connection with that slug already exists, a revision is created. `POST /idps/query` pages through a project's connections. `GET /idps/{id}` reads one connection at its newest revision. `GET /idps/{id}/revisions` lists a connection's revisions newest first. `GET /idps/revisions/{revision_id}` reads one revision.

  The request and response bodies mirror the `idp-connection.json` schema, so a connection is typed the same way in a client as it is in a `.zitadel/idps/<slug>.json` file.

  No handler ships yet. Until the handlers ship, calling one of these endpoints returns 500 with the `internal` code.

- [#1243](https://github.com/zitadel/nextgen/pull/1243) [`85fb5ab`](https://github.com/zitadel/nextgen/commit/85fb5abc1edd8699b86898e57d31c4938a6228a5) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add `GET /users/me/projects`: the list of projects the signed-in person can act
  on. It answers from the grants they hold, either directly or through a team they
  belong to, so the list spans projects instead of being pinned to the one the
  calling credential is bound to. Authenticated with the session cookie, ordered
  by project id, and paged with `limit` and `page_token`.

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

- [#1129](https://github.com/zitadel/nextgen/pull/1129) [`b70e520`](https://github.com/zitadel/nextgen/commit/b70e52035b433e7c3293c54be43352bb59e78dc2) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be created over the API.

  `POST /releases` bundles a release from revisions that already exist, supplied as `(kind, revision_id)` pairs; the handle each revision declares is read from the revision itself and recorded on the release. Submitting a set that a release already pins returns that release with `200` instead of creating a second one, so re-running a deploy on unchanged configuration is a no-op.

  A release pins at most 50 revisions. The bound counts resources rather than revisions — a release holds one revision of each — so it limits how much a project configures, not how often it changes.

  Every release is recorded in the audit stream as `release.created`, carrying what it pinned.

- [#1130](https://github.com/zitadel/nextgen/pull/1130) [`ce3c67c`](https://github.com/zitadel/nextgen/commit/ce3c67c10b7ef7f20a30335fedb07325b6146cad) Thanks [@vitorbari](https://github.com/vitorbari)! - Releases can now be read back over the API.

  `GET /releases` lists a project's releases newest first, carrying metadata only — the pinned set is omitted. `GET /releases/{release_id}` returns one release with the revisions it pins.

### Patch Changes

- [#1256](https://github.com/zitadel/nextgen/pull/1256) [`3a10eb6`](https://github.com/zitadel/nextgen/commit/3a10eb61dd7e597ccd5b62d8a39453fb7645673e) Thanks [@mridang](https://github.com/mridang)! - The auth-attempt API can now identify a user, so a client that renders no login step can sign one in. `POST /auth_attempts/{id}/challenges/{id}/verify` resolved an identifier proof against an attribute with an empty name, which matched nobody, so every proof was rejected. It now resolves the login name against the identifier each user schema designates (`x-identifier`), among that schema's users and uniquely registered values only, and it must identify exactly one user — none, or users of more than one schema, rejects the proof. The request is unchanged; the caller never names the property. The completed-factor payloads in an attempt response now also declare the `method` they are discriminated on, pinned per variant, which the server always sent but the schema forbade.

## 1.0.0-alpha.22

### Minor Changes

- [#1093](https://github.com/zitadel/nextgen/pull/1093) [`82186ce`](https://github.com/zitadel/nextgen/commit/82186ce7da8dd96cd0f178a3a7c9994d7ee00cea) Thanks [@grvijayan](https://github.com/grvijayan)! - Flow definitions are revisioned: `POST /flow_definitions` publishes a new
  revision on every call, so a repeated `name` no longer returns 409, and
  `GET /flow_definitions` accepts a `name` filter that lists one flow's
  revisions newest first.

- [#1155](https://github.com/zitadel/nextgen/pull/1155) [`af21963`](https://github.com/zitadel/nextgen/commit/af21963a99d6f827699249fa524fbc64f2e6baab) Thanks [@vitorbari](https://github.com/vitorbari)! - The events API defines the `release.created` event type and its payload.

  The payload carries the release's `content_hash`, its audit metadata (`message`, `git_sha`, `git_dirty`) and the `(kind, handle, revision_id)` tuples the release pins, so an audit stream answers what a release changed without reading the releases table. Nothing emits the event until `POST /releases` is implemented.

## 1.0.0-alpha.21

### Minor Changes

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

## 1.0.0-alpha.20

## 0.1.0-alpha.19

### Minor Changes

- [#900](https://github.com/zitadel/nextgen/pull/900) [`e26f376`](https://github.com/zitadel/nextgen/commit/e26f37617f5d3a3f92f00c07aad89a98ee9d754f) Thanks [@vitorbari](https://github.com/vitorbari)! - Nest a user's schema-defined content under `attributes`. `POST /users` takes `schema` plus an `attributes` document, and every user response carries `id`, `schema`, `attributes` and `metadata`. The user schema now validates `attributes` alone, so closed-world keywords such as `additionalProperties: false` behave as their author intended and a schema may declare a property named `id` or `metadata`. The schema pointer is named `schema` rather than `$schema`, and `POST /users` answers with the same representation a read returns.

  A user is stored as its attribute rows, so an empty `attributes` document is
  rejected with `user.invalid`, even where the schema itself accepts it. `POST
/users` also documents its `500`: when the user was created but could not be
  read back, the body carries its id in `details.user_id`, and the caller should
  fetch that user rather than repeat the create.

### Patch Changes

- [#856](https://github.com/zitadel/nextgen/pull/856) [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344) Thanks [@fforootd](https://github.com/fforootd)! - The package documentation now matches what the packages actually do. The Next and Nuxt guides drop the removed `api-base` attribute in favor of `configureZitadel()` and the `project` property; the Nuxt guide documents the Nuxt module (what `zitadel setup` wires) with its real options and the `useAuth()` / `useZitadelProject()` composables, alongside the hand-rolled middleware path with its full option set. `@zitadel/sdk-core` and `@zitadel/api` gain real documentation of their entry points, `@zitadel/config` gains a package README, and the SPA guides document the `ZitadelSession` card and point local no-proxy experiments at the local runtime's actual default port (8080). The flow-editing guide copied into `.zitadel/flows/` no longer suggests cross-flow `switch`/`pivot` transitions, which the runtime does not execute yet, and API examples use the real prefixed ID format (`proj_…`, `team_…`) instead of a retired naming scheme.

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

## 0.1.0-alpha.18

### Minor Changes

- [#739](https://github.com/zitadel/nextgen/pull/739) [`7120ce3`](https://github.com/zitadel/nextgen/commit/7120ce328eb9c63bbc6ff0bad0465c7f1f49e602) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add the project claim lifecycle endpoints to the API: `POST /projects/{project_id}/claim/init`, `GET /projects/{project_id}/claim/status`, and `POST /projects/{project_id}/claim/complete`, with matching methods on the generated `@zitadel/api` client. These let a developer start a claim from the CLI, poll its status, and finish it from the browser. The status response is modelled as discriminated `pending`/`completed` variants, and the contract carries the `proj.already_claimed` (409) and `proj.claim_expired` (410) error codes plus `429` rate-limit responses on polling and completion. The server handlers arrive separately, so the operations currently respond `501 Not Implemented`.

- [#637](https://github.com/zitadel/nextgen/pull/637) [`7ea32f8`](https://github.com/zitadel/nextgen/commit/7ea32f82b582e37944535b537940f035bdda8cde) Thanks [@wim07101993](https://github.com/wim07101993)! - Add `DELETE /users/{user_id}` to delete a user from a project. Requires an OAuth2 bearer with the `user.write` scope and returns `204 No Content`.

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

- [#649](https://github.com/zitadel/nextgen/pull/649) [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785) Thanks [@wim07101993](https://github.com/wim07101993)! - Give every project a full key set at creation. The project key encryption key (KEK) now wraps purpose-scoped keys — token, secret and cookie encryption plus an EdDSA token signing key — and callers resolve them by purpose instead of sharing a single data-encryption key. Adds a `signing_keys` table and per-purpose "one active key per project" constraints.

- [#617](https://github.com/zitadel/nextgen/pull/617) [`40c8537`](https://github.com/zitadel/nextgen/commit/40c8537efc12203fce05855b9536500a4a78621a) Thanks [@peintnermax](https://github.com/peintnermax)! - Add publishable-key support (ADR 036, first slice): `configureZitadel()` and the `ZitadelProject` handle accept an optional browser-safe `publishableKey`, which `getApi()` sends as the bearer on every call from that handle — enabling the browser to authenticate the handoff exchange without server-side secret injection. The server's console runtime document (`GET /console/runtime.json`) now serves the default project's publishable key (the origin-scoped preview credential, `project.read` only) alongside the project id, and the embedded console's login widget uses it.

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

- [#558](https://github.com/zitadel/nextgen/pull/558) [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8) Thanks [@fforootd](https://github.com/fforootd)! - Strip trailing slashes from base URLs with an `endsWith` loop instead of a
  regex CodeQL flags as polynomial on uncontrolled input.

## 0.1.0-alpha.17

## 0.1.0-alpha.16

### Minor Changes

- [#524](https://github.com/zitadel/nextgen/pull/524) [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19) Thanks [@fforootd](https://github.com/fforootd)! - `GET /sessions/me` now returns the signed-in user's `name` and `email` alongside `user_id`, hydrated from the conventional user-schema attributes (`name`, or `given_name` + `family_name`, and `email`). Signed-in surfaces such as `<zitadel-session>` render the human-readable identity instead of the raw user ID; both fields stay absent for anonymous sessions and schemas without those properties.

### Patch Changes

- [#497](https://github.com/zitadel/nextgen/pull/497) [`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87) Thanks [@fforootd](https://github.com/fforootd)! - The passkey origin-allowlist rejection now names the allowed origins (e.g. `origin "http://127.0.0.1:3000" is not allowed for this project (allowed: http://localhost:3000)`), and `<zitadel-login>` surfaces the server's error message instead of a generic "returned 400". `@zitadel/api` exports the new `apiErrorMessage` helper for extracting the server error envelope from an `ApiError`.

## 0.1.0-alpha.15

## 0.1.0-alpha.14

### Minor Changes

- [#341](https://github.com/zitadel/nextgen/pull/341) [`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007) Thanks [@fforootd](https://github.com/fforootd)! - Scaffold editable schema and flow config from shared local defaults, add project default seeding control, and seed sync state so plan is idempotent immediately after setup.

## 0.1.0-alpha.13

### Patch Changes

- [#417](https://github.com/zitadel/nextgen/pull/417) [`b574f3a`](https://github.com/zitadel/nextgen/commit/b574f3a6e6122439fadd6f971b73a61b8554f293) Thanks [@fforootd](https://github.com/fforootd)! - Label passkey registrations with collected identifiers and request discoverable credentials while keeping WebAuthn user handles opaque.

## 0.1.0-alpha.12

### Patch Changes

- [#386](https://github.com/zitadel/nextgen/pull/386) [`a2f6526`](https://github.com/zitadel/nextgen/commit/a2f65266e00ee461e8e7fb1dee35e5add30b7199) Thanks [@wim07101993](https://github.com/wim07101993)! - Fixed some examples which represent flow-definition-step in the openapi examples.

## 0.1.0-alpha.11

## 0.1.0-alpha.10

## 0.1.0-alpha.9

## 0.1.0-alpha.8

## 0.1.0-alpha.7

## 0.1.0-alpha.6

## 0.1.0-alpha.5

## 0.1.0-alpha.4

## 0.1.0-alpha.3

## 0.1.0-alpha.2

### Patch Changes

- [#268](https://github.com/zitadel/nextgen/pull/268) [`b0094f4`](https://github.com/zitadel/nextgen/commit/b0094f4255854c571664e746f70447c365c52af2) Thanks [@mridang](https://github.com/mridang)! - Fix `configureZitadel()` so its state survives when more than one copy of `@zitadel/api/config` ends up loaded — the standalone components bundle inlines its own copy, and dual-package hazards / duplicate `node_modules` trees in a monorepo can load a second copy alongside the app's. Previously each module instance held its own `let currentProject`, so a `configureZitadel()` call in one was invisible to `getZitadelConfig()` in another and the components silently saw no config. The slot now lives on `globalThis` under a `Symbol.for(...)` key, which the global symbol registry resolves to the same symbol identity in every copy of the module evaluated in the same JS realm — separate realms (iframes, Node `vm` contexts, worker threads) still have their own registries.

## 0.1.0-alpha.0

### Minor Changes

- [#206](https://github.com/zitadel/nextgen/pull/206) [`3aa1d5f`](https://github.com/zitadel/nextgen/commit/3aa1d5f62af87fe4b6658dbed914bac515e3f0de) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Wire up the end-to-end passkey registration and login flow across the
  API, component, and SDK surfaces:
  - `@zitadel/api`: expose the passkey registration OpenAPI contract to the
    generated TypeScript client.
  - `@zitadel/components`: refresh the `<zl-passkey>` atom and the
    `<zitadel-login>` orchestrator templates (consolidated `default.liquid` +
    `layout-chrome.css`, dropped the standalone passkey-upsell/signed-in
    partials) and expand the `en`/`de` locale strings for the passkey steps.
  - `@zitadel/sdk-next`: extend `auth` and the request `middleware` to drive the
    passkey register/login round-trip.
  - `@zitadel/sdk-core`: adjust JWT handling to support the flow.

- [#209](https://github.com/zitadel/nextgen/pull/209) [`fdabcff`](https://github.com/zitadel/nextgen/commit/fdabcffb28a0058375d97f671152ebb3075f3703) Thanks [@bastionstack](https://github.com/bastionstack)! - Rename the public packages to the `@zitadel` scope and publish them to npm via changesets with GitHub OIDC trusted publishing. This is the first `@zitadel/*`-scoped release line, cut as an `alpha` prerelease.
