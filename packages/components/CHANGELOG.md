# @zitadel/components

## 0.12.0

### Minor Changes

- [#3814](https://github.com/zitadel/nextgen/pull/3814) [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da) - `POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enforced`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. A sign-in now evaluates `authentication`: with `"mfa_enforced": true` it completes only with a password and a passkey, or with a passkey that verified the user. Otherwise a login flow stays on its step with `error.unmet_authentication_requirements`, which `<zitadel-login>` shows as a text, and `createAuthAttemptHandoff` returns `409` with `att.unmet_authentication_requirements`, also for an attempt that steps up a session. Such an authentication attempt lists in `required_factors` the methods that would complete it. A sign-in follows the policy of the release it started under. A session answers an authorization request without a sign-in only when its checks meet the `authentication` policy of the release that serves the request. Otherwise the user gets the sign-in step and no code is issued, a `prompt=none` request gets `error=login_required`, the server does not end the session, and it records a `policy.evaluate.denied` event with the operation `auth.attempt.hand_off`. A token refresh and a session read do not evaluate `authentication` yet, and no enrollment evaluates `factor_enrollment`, so its settings have no effect. `POST /policies/evaluate` and `zitadel policy test` accept the `authentication` policy: a request or a case in `.zitadel/policies/authentication.test.json` names an `operation` and states the completed checks in `facts.completed_factors`, and with `"mfa_enforced": true` it is refused with the violation `mfa` unless the checks prove two factor types. A refusal for `auth.attempt.hand_off` also has the `code` `att.unmet_authentication_requirements` when the checks hold a password, a passkey or an external sign-in. With `"mfa_enforced": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.

- [#4221](https://github.com/zitadel/nextgen/pull/4221) [`09fd9c2`](https://github.com/zitadel/nextgen/commit/09fd9c29d37bffc9781954ea51c24d0536f93aa7) - Make an explicit `purpose="login"` win over the `flow_purpose` query parameter of the page, as any other `purpose` does; an unset `purpose` still lets the parameter decide.
  
  **Breaking:** an app that sets `purpose="login"` and relied on the `flow_purpose` query parameter to override it now starts a login flow. Leave `purpose` unset on the page that the parameter should decide.

- [#4331](https://github.com/zitadel/nextgen/pull/4331) [`34c03e8`](https://github.com/zitadel/nextgen/commit/34c03e807fc3b8a639af97ff1be278f4fe291bb6) - `<zitadel-login>` now shows the maximum password length next to the minimum under the password field while someone chooses a password, instead of only after a password that is too long is submitted. A template that uses `fieldRuleHint` shows it too.

- [#4193](https://github.com/zitadel/nextgen/pull/4193) [`5c0775b`](https://github.com/zitadel/nextgen/commit/5c0775bbeb813323d2f397e6b098eded1c1e0a27) - The SDKs and `<zitadel-login>` now share one check for a path on the site, so a path that could lead to another host cannot reach a redirect. A space or a non-ASCII character in a path option is percent-encoded, and `signIn()` drops a `next` parameter that its `redirectTo` carries itself.
  
  **Breaking:** `signIn()` refuses a `loginPath` or `redirectTo` with a control character, and a `loginPath` with an empty, `.` or `..` segment. The `loginPath`, `redirectTo` and `basePath` options of the middleware and the route guards refuse such segments too, plain or percent-encoded, such as `/auth//login` or `/app/./home`: change those paths to ones without them. `sameOriginPath` is no longer exported from `@zitadel/sdk-core/session`.

- [#4242](https://github.com/zitadel/nextgen/pull/4242) [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8) - A user who signed in only at an external provider can now add a passkey in a login flow only when the provider reports, in `auth_time`, that the user authenticated during that sign-in. Otherwise `<zitadel-login>` sends the user to the provider again with `max_age=0`, and shows the passkey step again after the return. See https://preview.zitadel.com/docs/guides/social-sign-in#add-a-passkey-after-a-provider-sign-in.
  
  **Breaking:** a user of a provider that returns no `auth_time` can no longer add a passkey after a provider-only sign-in. The step returns `error.unmet_authentication_requirements`, and the event `auth.factor.passkey.enrollment_refused` has the reason `external_sign_in_not_recent`. `submitFlowStep` accepts `return_target` on any action, and a client that drives flows itself sends it with `passkey_register` to get the `sso-redirect` step.

- [#3791](https://github.com/zitadel/nextgen/pull/3791) [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4) - `zitadel setup --preset password-passkey` scaffolds a login flow that follows the password with a passkey step, where a user can use a passkey, create one or skip, and a sign-up that offers to create a passkey after the password. Users can enroll a passkey before a project requires MFA; remove the skip actions first. `<zitadel-login>` shows both steps in English, German and Italian.

- [#4014](https://github.com/zitadel/nextgen/pull/4014) [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b) - The platform is never a project that a client names. `@zitadel/api` and the Go client now have the platform's operations as methods of their own, such as `queryPlatformUsers` beside `queryUsers` and `getMyPlatformUser` for the person signed in. Each operation records the project operation it stands for (`platformOf`). The console's screens for the platform are the root's, at `/users` and `/teams` with no `?project=`. A customer's project is always named, as in `/users?project=proj_…`. `zitadel api` calls the platform's own operations as you. `search` still takes the folder's project secret and searches that project. The CLI manages the platform's teams with `zitadel platform team member add|rm` and `zitadel platform team role get|set|rm`.
  
  **Breaking:** `PLATFORM_PROJECT_ID` and `platformPath` (`@zitadel/api/runtime/platform`) are removed. In Go, `api.PlatformProjectID` and `api.PlatformClient` are removed. Call the platform's own method instead, such as `getMyPlatformUser`. `GET /platform/users/me/projects` no longer takes `exclude_platform`, because it never lists the platform. `zitadel api getMyUser` and the other operations that read a project's own signed-in user are refused for you, with a hint to the platform's own operation, such as `getMyPlatformUser`. Response bodies still carry the platform's id where a resource names its project.

- [#4002](https://github.com/zitadel/nextgen/pull/4002) [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63) - Every API operation inside a project now names that project in its path, such as `GET /api/v1/projects/{project_id}/users/{user_id}`, and the platform's own users, teams, sessions and sign-in live under `/api/v1/platform/…`. A call that names no project no longer falls back to the platform: the `zitadel` CLI and the MCP server ask for a project instead.
  
  **Breaking:** the old paths, and `project_id` in request bodies and query strings, stop answering. Upgrade the server, `@zitadel/api`, the SDKs, `<zitadel-login>` and the `zitadel` CLI together; apps on an older SDK cannot sign in to an upgraded server until they move to this release. A project secret on another project's path is now refused with `403 auth.project_mismatch` instead of `404`. In the CLI, `zitadel project get`, `list` and `update` act as you and no longer take `--env`, `--env-file` or `--project`; use a `zitadel platform …` command to act on the platform.
  
  **Breaking (SDKs):** `useMyProjects` (React, Next.js, Vue, Nuxt, Solid, SolidStart, Svelte, SvelteKit, Qwik, Qwik City, TanStack Start) and `injectMyProjects` (Angular) are removed, and so is `projects()` on the server's `getMe()`. The projects a person can act on are a platform account's, answered at `/platform/users/me/projects`; an app's session belongs to its own project and was refused there. Drop the hook; an app that lists a platform person's projects calls the `@zitadel/api` client's `listMyProjects` with a platform session.

- [#4202](https://github.com/zitadel/nextgen/pull/4202) [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68) - Add `accountName`, `flowPurpose` and `teamId` to `signIn()`, the server `ensureAuthenticated()`, the `signedIn()` route guards and `<zitadel-login>`, to pre-fill the sign-in field, open a screen such as `register`, and scope the sign-in to a team; see [the SDK docs](https://zitadel.com/docs/sdks/react).

- [#4089](https://github.com/zitadel/nextgen/pull/4089) [`6be5a60`](https://github.com/zitadel/nextgen/commit/6be5a60658125ef83effcef507b4ecbaf2c52592) - Every SDK has `signIn()` and `signOut()`. When `signOut()` ends a session, or finds that the session of the user the page shows has already ended, it fires `zitadel-signout` on `document`; the sign-out buttons fire it on their own element. The session hooks, `signOut()` and the widgets share one session per page, so a sign-out through any of them shows in all of them. A widget removed from the page before its sign-out answers does not navigate.
  
  **Breaking:** nothing waits for the listeners of `zitadel-signout` any more, and its detail no longer carries `waitUntil`. If something must finish before the user leaves, do it before you call `signOut()`. With `<zitadel-logout>` or `<zitadel-session>`, leave out `post-sign-out-url` and navigate yourself from the listener once your work is done.
  
  **Breaking:** `@zitadel/sdk-core/session` no longer exports `getSession` and `ZitadelGetSessionOptions`; read the session with `sessionStore()` or `useSession()`.

- [#4113](https://github.com/zitadel/nextgen/pull/4113) [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67) - Adds Sign in with Claude and Sign in with ChatGPT: `zitadel connection add claude` and `zitadel connection add chatgpt` set up the connection. When Claude or ChatGPT asks an authorization request to sign the person in with them (`idp_hint=claude`, or ChatGPT's `target_flow=chatgpt_siwc`), the flow names that provider in `step.sso_hint` and `<zitadel-login>` starts its sign-in once, without a click, so people can sign up from a Claude or ChatGPT connector. `idp_hint` may also name any connection by its slug.

### Patch Changes

- [#4290](https://github.com/zitadel/nextgen/pull/4290) [`3c17915`](https://github.com/zitadel/nextgen/commit/3c17915fcb73845c589171f7ef87f9655256c56e) - The console's branding preview keeps a template inside the preview area, also what the template fixes to the window. A link in a `<zitadel-login>` with `preview-state` is no longer followed.

- [#4273](https://github.com/zitadel/nextgen/pull/4273) [`6ae230f`](https://github.com/zitadel/nextgen/commit/6ae230fb694afe861067e12beb1e7612b414f279) - The consent step of `<zitadel-login>` always shows who asks, who published the app's name, where the answer goes, the API and the warning about an app on the visitor's own device. A custom login template can still place and word the summary, but values it leaves out of `<zl-consent>`, or sets itself, are replaced with the step's own.

- [#4080](https://github.com/zitadel/nextgen/pull/4080) [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426) - The docs, the READMEs and the `zitadel-cli` skill name every operation by the path the server serves since the project moved into the path: `/projects/{project_id}/…` for a project's operations and `/platform/…` for the platform's own, such as personal access tokens. The quickstart's and the API reference's `curl` examples, the personal access token guide and the SDK proxy page called paths that now answer `404`.
  
  `zitadel api --help` shows a path that exists (`/projects/proj_…/users/user_…/teams`) and says a path names its project. A `404` with `req.not_found` from `@zitadel/api` now says the client and the server are likely different versions, in either direction: an app on an SDK released before this change calls paths the server has moved.

- [#4015](https://github.com/zitadel/nextgen/pull/4015) [`bbfb554`](https://github.com/zitadel/nextgen/commit/bbfb55455443aa293b61805e17582da89798781d) - `<zitadel-login>` now requires DOMPurify 3.5.1 or later to sanitise templates in browsers without the HTML Sanitizer API.

- [#4208](https://github.com/zitadel/nextgen/pull/4208) [`b90f6ad`](https://github.com/zitadel/nextgen/commit/b90f6ad69001f268a4e29ca9982c8a888ce7efcf) - `<zl-select>` names its native control with a `<label for>` instead of an `aria-labelledby` that Chrome DevTools reports as matching no element id, so the register step of the login widget raises one fewer DevTools Issue.

- [#4017](https://github.com/zitadel/nextgen/pull/4017) [`5cf285f`](https://github.com/zitadel/nextgen/commit/5cf285fc4c3c9f741ad0c2254eb6030f621907bc) - The login widgets now say "1 character" for a length of one, where they said "1 characters". A logout avatar's initial keeps an emoji or other multi-code-unit character whole, and every case change follows the page's language, so a Turkish label starts with "İ".

- [#3695](https://github.com/zitadel/nextgen/pull/3695) [`03b40ae`](https://github.com/zitadel/nextgen/commit/03b40ae22d783d15f26a149eefa471472bbed675) - A sign-in or sign-out made with the components in one tab now updates the session elements and the SDK session hooks such as `useSession` in the site's other open tabs, which fire a `zitadel-session-changed` event on `document`.

- [#3667](https://github.com/zitadel/nextgen/pull/3667) [`2b4cc3a`](https://github.com/zitadel/nextgen/commit/2b4cc3a03b99e6f7a424a0b964d215e53df8bacd) - `<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` no longer act on a sign-in or sign-out that answers after they were removed from the page: they do not exchange a handoff or navigate the browser. A widget that is only moved in the page keeps working, and so does one that a host's own `zitadel-flow-complete` or `zitadel-signout` listener removes.
- Updated dependencies [[`4d6a8d3`](https://github.com/zitadel/nextgen/commit/4d6a8d3ba588d743bc8b6d049fa836ea15f5c62e), [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62), [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da), [`b9ac9c2`](https://github.com/zitadel/nextgen/commit/b9ac9c24416b7eb5d553709099693ec4ffd9d05c), [`5827104`](https://github.com/zitadel/nextgen/commit/5827104f907d2b4b46dfb0940507b820a3da7744), [`100800e`](https://github.com/zitadel/nextgen/commit/100800e02e7d9021dff1376f8a79a8cf196b82cc), [`8963496`](https://github.com/zitadel/nextgen/commit/8963496998cc826c45d6f4100eca04f5c794ea2e), [`01ddde7`](https://github.com/zitadel/nextgen/commit/01ddde7448154bbbb596dd01c9d8402d32f18d12), [`e7a6f9f`](https://github.com/zitadel/nextgen/commit/e7a6f9f9b7fe9e3421806e28bcfafec65c8a9d81), [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4), [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a), [`4efcc3c`](https://github.com/zitadel/nextgen/commit/4efcc3cbde7084354b49175ed676bcb7f2312e3d), [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67), [`738293d`](https://github.com/zitadel/nextgen/commit/738293d1db20e634b8355edff4a7416fe8049b21)]:
  - @zitadel/config@0.12.0

## 0.11.0

### Minor Changes

- [#3616](https://github.com/zitadel/nextgen/pull/3616) [`3b016ea`](https://github.com/zitadel/nextgen/commit/3b016ea55018c4e276546e2e407082f46cf6daf4) - `<zitadel-login>` says which application the visitor signs in to when an OAuth client sent them: the first step's subtitle reads "to continue to Acme Reports". Templates get the client as `client`, and `<step>.description.client` words the subtitle. See [Customize the login text](https://preview.zitadel.com/docs/guides/customize-copy#sign-ins-an-application-asks-for).

- [#3488](https://github.com/zitadel/nextgen/pull/3488) [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade) - The platform project's OAuth issuer serves a client that presents the URL of its client ID metadata document as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do: no registration and no secret. The [consent step](https://preview.zitadel.com/docs/reference/api/flows/createFlow) shows who publishes the client's name. Set `oauth.client_documents` (`NEXTGEN_OAUTH_CLIENT_DOCUMENTS`) to `false` to admit registered clients only.
  
  **Breaking:** the authorization endpoint's error redirects now carry `iss` (RFC 9207), and the metadata advertises it: a client that compares the whole redirect URL must accept the parameter.

- [#3495](https://github.com/zitadel/nextgen/pull/3495) [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805) - The OAuth server issues refresh tokens: a client whose `grant_types` list `refresh_token` asks for `offline_access`, the consent screen shows it, and the token endpoint answers `grant_type=refresh_token` with a new access token and the refresh token that replaces the old one. The `auth.token.issued` and `auth.token.revoked` events of a refresh grant name its client in `client_id`. See [Enable OAuth](https://preview.zitadel.com/docs/guides/enable-oauth).
  
  **Breaking:** the token endpoint refuses a `resource` that is not the one the authorization request named, with `invalid_target`; it ignored the parameter before, so send the same value in both requests or leave it out of the token request. Its response now carries `scope` whenever the request was granted one. The `reason` of an `auth.request.exchange.failed` event has a new value, `resource_mismatch`.

- [#3494](https://github.com/zitadel/nextgen/pull/3494) [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802) - A sign-in now answers an OAuth authorization request: [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow) with `auth_request_id` ends in a redirect to the client with its code, and asks the person for consent first when the client is not the project's own. `<zitadel-login>` reads the request from the page's `auth_request` parameter and renders the consent step with the new `<zl-consent>` atom, which the built-in and the ejectable templates place; a template that leaves it out gets it back before its first button. The person chooses which scopes to grant: reading starts ticked, every change and delete takes a deliberate tick, and the client gets a token for the chosen scopes only. The scopes are in a section per access (view, create and change, delete), each closed to one line: a checkbox that grants all of it, how many of its scopes are granted, and a button that opens them. A login UI of your own names the grant in the `accept` submission's `fields.scopes`; when the request asks for an API's scopes, an accept that grants none of them, or leaves `fields.scopes` out, is refused with `400 flow.consent_scopes_invalid`. Word your API's scopes in your app's `locales` (`consent.scope.<scope>`).
  
  **Breaking:** a flow definition can no longer name a step `consent` or `account_choice`: the server inserts those steps itself, and the server, the meta-schema and the config validator refuse a definition that uses either name, so rename the step. `createFlow` now refuses an `auth_request_id` unless the browser holds the cookie the authorization endpoint set for that request and sends the request from the issuer's origin; it answers `400` with the new error code `flow.auth_request_invalid`.

- [#1937](https://github.com/zitadel/nextgen/pull/1937) [`e9a9c16`](https://github.com/zitadel/nextgen/commit/e9a9c16196006cb12ace72a5705243517e4bac68) - `<zitadel-session>` and `<zitadel-logout>` now fire `zitadel-session-error` when loading the session or signing out fails with anything other than the backend's no-session answer. The detail is `{ status?, code?, message, phase }`, with `phase` set to `"load"` or `"signout"`, and the SDKs surface it as an `onSessionError` callback (`onSessionError$` in Qwik), typed as `ZitadelSessionErrorDetail`. A failed load shows its error in the session card; the avatar menu stays hidden.

### Patch Changes

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Each login flow keeps its state in a cookie of its own, `_zflow_{flow_id}`, in place of the one `_zflow` per host, so two sign-ins in one browser no longer end each other. A response whose flow `id` changed, after a pivot or a pop, moves the cookie to the new `id` and deletes the old one. A browser keeps the cookies of at most three flows: `POST /flows` deletes the oldest flow cookies the request carried beyond that, which ends those flows. `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit` no longer declare a `_zflow` cookie parameter, so the generated clients lose it: a client that is not a browser sends back the `_zflow_{flow_id}` cookie the last response set. Without it, `GET /flows/{flow_id}` answers `404` with `flow.not_found` and a submit answers `401` with `flow.cookie_invalid`. The operations name the cookie in a new spec extension, `x-zitadel-cookie`, which the `operations` export of `@zitadel/api` carries as `cookie`, and from which the CLI still refuses to call them. `<zitadel-login>` starts a new flow when the one in the URL answers `404` or `410`, and `@zitadel/testing`'s `seedSession` carries the per-flow cookie.

- [#3708](https://github.com/zitadel/nextgen/pull/3708) [`39f39d3`](https://github.com/zitadel/nextgen/commit/39f39d369d56e457fb29e49713f0a1aec670486f) - The `<zitadel-login>` widget now starts a fresh sign-in, and tells the user why, when a step is submitted after its flow cookie expired or went missing.

- [#3722](https://github.com/zitadel/nextgen/pull/3722) [`9c59214`](https://github.com/zitadel/nextgen/commit/9c5921445b32de8b310fc4da9c6b720a2962eab5) - A `<zitadel-login>` whose flow cookie the browser did not send (`flow.cookie_invalid`) no longer starts a fresh flow, which looped on every submit when the browser never sends the cookie, as from a cross-site frame. It now asks the user to reload the page or open the sign-in page in its own tab. A flow cookie that expired (`flow.cookie_expired`) still starts a fresh flow.

- [#3469](https://github.com/zitadel/nextgen/pull/3469) [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49) - `<zitadel-login>` marks a checkbox the user schema pins to `const: true`, such as accepting terms, with the required asterisk and blocks the step until it is ticked. The flow API now returns that rule as `validation.const` on the field.

- [#3612](https://github.com/zitadel/nextgen/pull/3612) [`f16e40a`](https://github.com/zitadel/nextgen/commit/f16e40a4d00bf435dc70899ff19140015f4871f9) - A cancelled passkey prompt in the login now reads "Passkey authentication failed." instead of "The passkey prompt was closed before completing.", in every built-in language.

- [#1935](https://github.com/zitadel/nextgen/pull/1935) [`3392a0d`](https://github.com/zitadel/nextgen/commit/3392a0d4ca3c841181cbca867fc2b055e8664791) - `<zitadel-logout>` no longer shows an empty avatar with a Sign out button while the session loads, when nobody is signed in, or after signing out without a `post-sign-out-url`; a projected `<template>` likewise appears only once someone is signed in and is removed after signing out in place.
- Updated dependencies [[`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49), [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77), [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade), [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`589027c`](https://github.com/zitadel/nextgen/commit/589027c170cdc277b18a9f9acb72d6176570b4a1)]:
  - @zitadel/config@0.11.0

## 0.10.0

### Minor Changes

- [#3257](https://github.com/zitadel/nextgen/pull/3257) [`44f8d9b`](https://github.com/zitadel/nextgen/commit/44f8d9b3a0583517eab198ddd8075e7f9ad12c61) - The console's login flow screen draws the flow as a canvas: a card per step sketching its fields and actions in the project's branding, and a named arrow per transition. It zooms by Ctrl or ⌘ and the wheel, a pinch or the keyboard, pans by drag, opens full screen, and isolates a step's transitions in and out on hover or focus.
  
  `@zitadel/components` exports `brandingDeclarations(branding, side)`, the `--zl-*` values a branding revision paints for one side, for hosts that set them on an element rather than adopting the stylesheet.

- [#3386](https://github.com/zitadel/nextgen/pull/3386) [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89) - `<zitadel-login>` now loads only what a page uses: the template engine, the HTML sanitiser and the German or Italian texts load when a page first needs them, so every SDK's app stays under the bundlers' 500 kB chunk warning. `standalone.mjs` is now minified. `@zitadel/config/template-tags` holds the template tag names without the validator.
  
  **Breaking:** `de`, `it` and `builtinLocales` are no longer exported from the package root or `@zitadel/components/orchestrator`. Import them from `@zitadel/components/locales`; the widget still picks the translation for the page's language by itself.

- [#3321](https://github.com/zitadel/nextgen/pull/3321) [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb) - Every SDK now has a warning-free API reference that documents each export, prop, event and option, and exports the same names for the same things. Each framework SDK also exports the widgets of its UI SDK from a `./components` entry, so an app imports everything for its framework from one package. The Angular components use signal inputs and outputs.
  
  **Breaking:** the names that carried the alpha codename now say Zitadel: `createNextgenHandle`, `createNextgenOnRequest`, `createNextgenRequestMiddleware`, `createNextgenMiddleware` and `nextgenMiddleware` are `createZitadelHandle`, `createZitadelOnRequest`, `createZitadelRequestMiddleware`, `createZitadelMiddleware` and `zitadelMiddleware`; `NextgenSession` is `ZitadelAuthSession`; `NextgenMiddlewareOptions` is `ZitadelMiddlewareOptions`; `NextgenProvider` is `ZitadelProvider`; `NextgenHandle` is `ZitadelHandle`; in TanStack Start `NextgenRequestOptions`, `NextgenRequestDecision` and `handleNextgenRequest` are `ZitadelRequestOptions`, `ZitadelRequestResult` and `handleZitadelRequest`; the `nextgenAuth` key on `event.locals`, `event.context` and the Qwik shared map is `zitadelAuth`; the internal header is `x-zitadel-auth-token`; the Qwik Router route file is `plugin@zitadel.ts`; and the Nuxt module key and variables are `zitadel` and `NUXT_ZITADEL_*`, `useState("nextgen-auth")` is `useState("zitadel-auth")`, and `runtimeConfig.public.nextgenProxyPath`, `nextgenApiBase` and `NUXT_PUBLIC_NEXTGEN_*` are `zitadelProxyPath`, `zitadelApiBase` and `NUXT_PUBLIC_ZITADEL_*`. A Nuxt app that keeps any old Nuxt name now fails to build or to start instead of losing its `protectedRoutes`. The legacy `__nextgen_session` cookie is no longer handled; the server already refuses that name. The `/__nextgen` proxy path is unchanged. Also: `@zitadel/sdk-tanstack-start/react` is `@zitadel/sdk-tanstack-start/components`; the Angular classes lose their `Component` suffix and need Angular 19 or newer (`zitadel setup` now refuses Angular 17 and 18); their inputs are read-only signals (`input()`), so code that assigned an input directly (`component.project = value`) must bind it in a template or call `setInput`, and code that read it as a plain value reads `component.project()`; `ZitadelLoginProps` and its siblings are one type per widget, and in Angular they are the inputs only; the flow types come from `@zitadel/sdk-core` (`ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`) instead of the generated client; every UI SDK no longer re-exports `ZitadelLoginConfig`, `ZitadelLogoutConfig`, `ZitadelSessionConfig`, the `*Handlers` types, `ZitadelNavigationDetail` or the wrapper attribute types (`ZitadelWidgetAttributes`, `WithZitadelWidgetAttributes`, `Zitadel*ReactProps` and `Zitadel*SvelteProps`); the config, handler and navigation types are in `@zitadel/sdk-core/types`; the `./components` entry of `@zitadel/sdk-tanstack-start` no longer re-exports the session, event and widget-name types; and the helper types `ZitadelWidgetName`, `ZitadelWidgetTag`, `ZitadelStandardAttributeName`, `ZitadelStandardAttributes`, `ZitadelStandardAttributeProps` and the `Zitadel*EventMap` interfaces are no longer exported. The `getSession` option type of `@zitadel/sdk-next` is the `@zitadel/sdk-core` type, which is not a breaking change. Angular's `configureZitadel` is now the shared one, which registers the project once and returns the first handle if it is called again with different values. Every exported type of every SDK now carries the `Zitadel` prefix, so it no longer collides with the types of an app or of an auth library. The most visible renames are `AuthResult` to `ZitadelAuthResult`, `AuthState` to `ZitadelAuthState`, `UnauthState` to `ZitadelUnauthState`, `ClientAuthResult` to `ZitadelClientAuthResult`, `ClientSession` to `ZitadelClientSession`, `AuthOptions` to `ZitadelAuthOptions`, `ProxyHandler` to `ZitadelProxyHandler` and `SessionStore` to `ZitadelSessionStore`.
  
  **Breaking in `@zitadel/components`:** a login flow navigates only to an `http` or `https` URL, so a custom-scheme `redirect_uri` such as `myapp://callback` now fails instead of navigating; `ZitadelFlowStep` is now `name`, `purpose`, `notice` and `error`, so code that reads `step.redirect_url` or `step.fields` fails to compile; `ZitadelRuntimeInput` is `ZitadelRuntimeOptions`; and the sanitiser removes every `on*` attribute, also from `zl-*` elements.
  
  **Behavior:** the login redirect of `@zitadel/sdk-qwik-router` is an absolute URL like the other server SDKs, a proxied redirect keeps a path that starts with several slashes on the origin of the app, and the proxy sends the project secret only on a handoff exchange that the browser marks `Sec-Fetch-Site: same-origin`, or, from an older browser that sends no such header, with an `Origin` that names the host of the app, so a page on another site can no longer sign a visitor in as someone else through the proxy. The Nuxt settings `protectedRoutes`, `ignoredRoutes`, `allowedAlgorithms`, `allowedTokenTypes` and `audience` also accept a comma-separated string. Also: an empty `url` or `projectSecret` now counts as unset in every server SDK and falls back to the next source, `projectSecret` is an option of every server SDK except the Nuxt module, and `protectedRoutes` also matches the percent-decoded path, so `/%61dmin` is protected like `/admin`.
  
  **Breaking in `@zitadel/sdk-core`:** `requiresProjectSecret` takes the request headers as a third argument, `validateOpaqueSessionToken` is removed, `checkOpaqueSessionToken`, `serverSessionCookieName` and `sessionCookieName` take one options object, and `getSession` (also the one of `@zitadel/sdk-next`) throws a `ZitadelRuntimeError` with a `code` instead of a plain `Error`.
  
  **Upgrading:** rename these in your app, or scaffold it again; `zitadel upgrade` does not rename them for you. `@zitadel/api` moves from the dependencies of the SDKs to their development dependencies, and no value export changed.

### Patch Changes

- [#3392](https://github.com/zitadel/nextgen/pull/3392) [`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b) - Every `@zitadel/api` request now takes its settings from one immutable `ZitadelClient`, so two clients on a page, such as an app's own and the sign-in widget's, can no longer leak a timeout, abort signal or token into each other's requests.
  
  **Breaking:** every generated operation takes its client as the first argument (`getProject(client, projectId)`), and calling one without it does not compile. `createZitadelClient(options)` is replaced by `createZitadelApi(new ZitadelClient({ baseUrl, token }))`, which binds every operation to one client. `pagedFunctions[name].withToken` takes and returns the generated function's full arguments, its client first. `getApi(project)` still binds every operation to the project's client, and `getClient(project)` returns that client. `setProxyPath`, `getProxyPath`, `getApiBaseUrl`, `setRequestPolicy`, `createApi` and the `@zitadel/api/runtime/auth` entry (`setApiAuthToken`, `setApiCsrfToken`, `setApiCsrfRejectionHandler` and their getters) are removed, and so is `CSRF_HEADER` from `@zitadel/api/runtime/fetch`: the client knows nothing of CSRF, and an app that needs the header passes its own `fetch` to the client. A client's `onRequest` runs before every request with a `ZitadelRequest` (the operation's name, URL and request), and stops the request by throwing. The generated `get…Url` builders are no longer exported; call the operation, which builds its own URL. `getApi(project)`, in `@zitadel/api/config` and re-exported by `@zitadel/sdk-core`, therefore no longer carries them, and it gains a `client` property holding the `ZitadelClient` every operation runs against. In `@zitadel/testing`, `ConnectedZitadel.api` and the seeding helpers take the bound `ZitadelApi` type, which `@zitadel/api/client` no longer calls `ZitadelClient`.

- [#3302](https://github.com/zitadel/nextgen/pull/3302) [`64490c2`](https://github.com/zitadel/nextgen/commit/64490c22d081dd8ff25fd723cb1cfc5fb3b5a110) - `<zitadel-login>` no longer asks for an email when your user schema's `x-identifier` is another field, such as `employee_number`: the sign-in screen's description needs no `locales` override any more. The passkey-first screen's fallback button now reads "Sign in another way" for every identifier.

- [#3309](https://github.com/zitadel/nextgen/pull/3309) [`462cc41`](https://github.com/zitadel/nextgen/commit/462cc412b8369062597233d8a473389a2490f818) - `<zitadel-login>` names no email in its notices and sign-in errors when your user schema's `x-identifier` is another field, such as `employee_number`. The notice on the sign-up screen a sign-in moved to reads `notice.user_not_found.custom_identifier` for such an identifier. For every identifier, a wrong password now reads "Wrong password.", a passkey that is not registered asks you to sign in another way, and a sign-up that moved to sign-in says that an account with these details already exists.

- [#3316](https://github.com/zitadel/nextgen/pull/3316) [`7c526cd`](https://github.com/zitadel/nextgen/commit/7c526cd0f9ba3d69c2b10d0d67530e9fb2f93ceb) - The hidden username field that `<zitadel-login>` renders on the password step now has an `id`. Chrome's Issues panel no longer reports it as a form field with neither an id nor a name, and the field stays out of the submitted fields.
- Updated dependencies [[`074a400`](https://github.com/zitadel/nextgen/commit/074a400c74c8929a5b3359fab0fb827c7ed2a8b6), [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8), [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89)]:
  - @zitadel/config@0.10.0

## 0.9.0

### Patch Changes

- Updated dependencies []:
  - @zitadel/config@0.9.0

## 0.8.0

### Patch Changes

- Updated dependencies [[`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`224b845`](https://github.com/zitadel/nextgen/commit/224b8451c3ebd7ffa9c37eccf25e0d47cb9453d8), [`a242dac`](https://github.com/zitadel/nextgen/commit/a242dacc9badeac3a451b89d2c6ef1e81031ccbf)]:
  - @zitadel/config@0.8.0

## 0.7.0

### Minor Changes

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

### Patch Changes

- [#3150](https://github.com/zitadel/nextgen/pull/3150) [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0) - Update dependencies to their latest minor and patch releases.

- [#2881](https://github.com/zitadel/nextgen/pull/2881) [`8ff8273`](https://github.com/zitadel/nextgen/commit/8ff8273110523e15480118027b97b68ae3bbe3f6) - The package READMEs, the test kit's hints for running inside this repository, and the CLI skill's login-UI reference name the repository's Turborepo commands instead of moon's.
- Updated dependencies [[`0c5c523`](https://github.com/zitadel/nextgen/commit/0c5c523d267b61b631f047ec4e29d8c0278ef462), [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd), [`80fc7e8`](https://github.com/zitadel/nextgen/commit/80fc7e8855d10e0127875c67bea19754864b4b79), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd), [`9ffa302`](https://github.com/zitadel/nextgen/commit/9ffa302ac7c5b063fe1abe061ebd0ffba1c72728), [`9379df0`](https://github.com/zitadel/nextgen/commit/9379df0c077481ac9eecaa24d292239241422355), [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce)]:
  - @zitadel/config@0.7.0

## 0.6.0

### Minor Changes

- [#2687](https://github.com/zitadel/nextgen/pull/2687) [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b) - User attributes must now match their schema's `format`. Creating a user, patching one and signing up all refuse a value like `not-an-email` for a `format: email` property, with `attributes_invalid` naming the attribute, so `zitadel users create` and `users update` do too. This covers the standard JSON Schema formats, such as `email`, `uri`, `uuid`, `date` and `date-time`. Any other format, such as `phone`, stays a label.
  
  **Breaking:** values stored before this change get no exception. A patch to a user holding a value that fails its `format` is refused until the same request corrects it, and a stored identifier that fails its `format` no longer signs in or starts recovery. Correct such values through `PATCH /users/{id}` or `zitadel users update`.
  
  In a login flow, a blank optional field with a format counts as unset, and a `date-time` field gets a date and time input.
  
  A `--user-file` document that creates a user with a bad value now stops the server from starting.

### Patch Changes

- [#2899](https://github.com/zitadel/nextgen/pull/2899) [`bcd9413`](https://github.com/zitadel/nextgen/commit/bcd9413e7f1065cde76afb4149fddadd3e843cb6) - `<zitadel-login>` keeps field names that collide with DOM property names, such as `name` or `title`, so a schema field named `name` no longer breaks registration. `createSanitiser()` no longer strips `id` or `name` values that match `document` or form properties, so do not insert its output into the main document.
- Updated dependencies [[`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`8f2033e`](https://github.com/zitadel/nextgen/commit/8f2033e8404f2eddbf77fd4438fdb8a5421ca950), [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`4860117`](https://github.com/zitadel/nextgen/commit/486011736d8891f7527ae684b15b6b295fa8ad38), [`d2409a3`](https://github.com/zitadel/nextgen/commit/d2409a323308123f9881b752ffc292d7a475bad6), [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b), [`e741248`](https://github.com/zitadel/nextgen/commit/e741248d1f4447ecda85c05395d209a011946bed)]:
  - @zitadel/config@0.6.0

## 0.5.0

### Minor Changes

- [#2533](https://github.com/zitadel/nextgen/pull/2533) [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db) - A login flow now chooses whether `<zitadel-login>` switches between sign-in and sign-up on its own, except on a step offering a provider that creates users, and `{ "purpose": "register" }` alone moves to another purpose. `zitadel deploy --dry-run` warns about a switch left out ([flows and schemas](https://preview.zitadel.com/docs/concepts/flows-and-schemas)).
  
  **Breaking:** a flow definition read back through the API (`GET` and list) leaves out a transition's `target` when the transition only names a `purpose`, and a client generated from an earlier API spec fails to read it because it requires `target`. Upgrade `@zitadel/api`, or regenerate your client from the new spec, before deploying a flow that uses the short form. A transition's `target` may no longer be `""`: leave it out instead.

### Patch Changes

- [#2675](https://github.com/zitadel/nextgen/pull/2675) [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560) - `<zitadel-login>`'s error for an unknown `flow-name`, the `@zitadel/components` and `@zitadel/config` READMEs and the branding API reference now name `zitadel deploy` instead of the removed `zitadel apply` and `zitadel plan`.

- [#2677](https://github.com/zitadel/nextgen/pull/2677) [`1420ccb`](https://github.com/zitadel/nextgen/commit/1420ccb257b7acae0d055c81c3886f1e8155a268) - `<zitadel-login>` no longer carries a typed password or one-time code to the next step: after "Use another account", or on any later step that asks for one, the field starts empty. A value the same step refuses is kept so it can be corrected.

- [#2681](https://github.com/zitadel/nextgen/pull/2681) [`f76173b`](https://github.com/zitadel/nextgen/commit/f76173bf6a4de80a8eb0c49692df1e21c1497e61) - `<zitadel-login>` checks a field's minimum and maximum length before submitting. `<zl-field>` shows only the error under a field while it has one, and its help text again once the error clears. A wrong password (`error.invalid_credentials`) now shows on the password field instead of in the form-level alert, so a custom template must render that field's error (`f.name | fieldError: errors`) to show it.

- [#2676](https://github.com/zitadel/nextgen/pull/2676) [`48d8872`](https://github.com/zitadel/nextgen/commit/48d88726409a2e414c5b9d9999d2c5701493788a) - `<zitadel-login>` now says which attribute is wrong when it cannot start a flow: a `purpose` that is not a flow purpose (with the valid ones), a `flow-name` that is not a valid name, a project id the server refuses or does not have, and a purpose no active flow serves.

- [#2553](https://github.com/zitadel/nextgen/pull/2553) [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121) - A sign-in runs only what is deployed. `zitadel origin rm` warns that a project with no origins admits no origin except a loopback origin, and the test kit deploys the bootstrapped release to its primary origins, which default to a loopback origin. `zitadel setup --dev-port` deploys the release the old port ran to the new one, and `zitadel doctor --fix` does the same for the issuer it makes primary, or says to deploy. `<zitadel-login>` says to deploy when it cannot start a flow because nothing is deployed.
  
  **Breaking:** a project with no origins no longer serves a flow to an arbitrary host. A flow with no `Origin`, or from a console origin the project does not list, needs a primary deployment and otherwise answers `rel.no_default`. A listed origin or a live preview with nothing deployed answers `rel.not_deployed`, and so does a primary origin added since the last deploy. A loopback origin the project does not list is no longer served the newest primary deployment: it answers `rel.not_deployed` until it is added as a primary origin and deployed to. The test kit registers `appOrigins` as primary origins, so each must be an exact URL; a wildcard pattern is refused.

- [#2598](https://github.com/zitadel/nextgen/pull/2598) [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd) - An SSO sign-in whose provider account is linked to a user of a schema the flow does not serve now ends with `flow.sso_user_schema_mismatch` instead of `flow.restart_required`. `<zitadel-login>` shows "This account can't sign in with this provider. Please try another way to sign in, or contact your administrator." in English, Italian and German, rather than asking the visitor to start again, which could never succeed.
- Updated dependencies [[`6777ed8`](https://github.com/zitadel/nextgen/commit/6777ed8c876124123732efc9f7887c2e5a056c63), [`2e14564`](https://github.com/zitadel/nextgen/commit/2e145640554b0a4ec4de20a7a02f47c01c1d1d90), [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560), [`9b687fe`](https://github.com/zitadel/nextgen/commit/9b687fe88342b80349bea5fecfdce94044fa1799), [`14d27d8`](https://github.com/zitadel/nextgen/commit/14d27d8ede0f092b9a7f2c09b374637cbcbb33e7), [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db), [`db8ecc2`](https://github.com/zitadel/nextgen/commit/db8ecc2e5192d43e5042590462eeb7bbde544e31), [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede), [`bbc6bc5`](https://github.com/zitadel/nextgen/commit/bbc6bc54255991e59d949553c95fe8ded17a7bd4), [`aa65acf`](https://github.com/zitadel/nextgen/commit/aa65acf7a7f7e8ab7f5d319592d20479e1adb0e7)]:
  - @zitadel/config@0.5.0

## 0.4.0

### Patch Changes

- [#2500](https://github.com/zitadel/nextgen/pull/2500) [`1ca73bd`](https://github.com/zitadel/nextgen/commit/1ca73bdeb158ad7b9f947e9c0b795cab33d93195) - Repeated clicks on Sign up or Sign in in `<zitadel-login>` no longer follow an empty anchor while a request is pending, avoiding unwanted URL and browser-history changes.

- [#2488](https://github.com/zitadel/nextgen/pull/2488) [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da) - The session cookie is now `__Host-zitadel_session`, which a browser accepts only from Zitadel's own host over https, so another site under the same domain can no longer plant a session. On `http://localhost` it is `zitadel_session`, so sign-in keeps working in Safari. An app's own, behind a server SDK or dev proxy, adds `_<project id>`.
  
  **Breaking:** every browser signs in again: cookies named `__nextgen_session` are no longer read. Update the server, the server SDKs, the CLI and `@zitadel/testing` together; an SDK from before this release keeps no session with this server, nor the other way round. In `@zitadel/testing`, `SESSION_COOKIE_NAME` is `__Host-zitadel_session`, and `sessionCookieName(projectId, url)` and the new `browserSessionCookieName(url)` name the cookies for the app's URL. `zitadel doctor` fails on the dev proxy of a single-page app set up before this release until `zitadel doctor --fix` updates it.
- Updated dependencies [[`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924)]:
  - @zitadel/config@0.4.0

## 0.3.0

### Patch Changes

- [#2417](https://github.com/zitadel/nextgen/pull/2417) [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15) - `<zitadel-login>` now shows the project's minimum password length under the password field while someone chooses a password, instead of only after a too-short submit. The designs `zitadel branding eject` copies show it too; a template you ejected earlier gets it by adding `| fieldRuleHint: f` to its `field_help` line. A field's clear button no longer appears while the field is empty.
- Updated dependencies [[`1f44571`](https://github.com/zitadel/nextgen/commit/1f445718ef34b78571a5b970665d7556eea79894), [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15)]:
  - @zitadel/config@0.3.0

## 0.2.0

### Minor Changes

- [#2236](https://github.com/zitadel/nextgen/pull/2236) [`dcc1282`](https://github.com/zitadel/nextgen/commit/dcc1282fc30ae06735cdeb627eb013e3ec35df4f) - A GitHub sign-in button in the login now shows the GitHub logo, in the button's text colour in light and dark mode; Google's logo is unchanged, and providers without a brand icon, such as custom OIDC connections, stay text-only.

- [#2231](https://github.com/zitadel/nextgen/pull/2231) [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5) - The password step of `<zitadel-login>` shows the account as a full-width chip that goes back to use another account, with an avatar generated from the typed identifier, so it never confirms an account exists; the console shows the same avatar. Custom templates get the chip as `<zl-account>`, and `<zl-avatar>` and `@zitadel/components/avatar` export the avatar for your own pages.

- [#2373](https://github.com/zitadel/nextgen/pull/2373) [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19) - `<zitadel-login>` now says why it switched between sign-in and sign-up by itself: an email without an account becomes a sign-up, with a note to fix a typo in the email field, and one with an account a sign-in; an identity provider sign-in without an account gets the same note. Flow API steps carry `purpose` and, after a switch, `notice`.
  
  **Upgrading a page or design from an earlier release:** a page that shows its own heading in place of the widget's should follow `step.purpose` from the `zitadel-flow-step` event, not step names, and a design ejected earlier shows the notice once its template renders `messages`, as the designs `zitadel branding eject` copies now do.

- [#2126](https://github.com/zitadel/nextgen/pull/2126) [`4bcb7c3`](https://github.com/zitadel/nextgen/commit/4bcb7c3a56d988929099e5c5431f705841963f92) - Where the user chooses a password, the login's password field now follows the project's password policy, its `min_length` and its `max_length` or the 64-character cap, and refuses a password outside them with the bound in the message. The fixed minimum of 8 is gone, so a project without a policy has none; sign-in steps carry no length rule.

### Patch Changes

- [#2317](https://github.com/zitadel/nextgen/pull/2317) [`5092d59`](https://github.com/zitadel/nextgen/commit/5092d59756c22718e3bd2c1d376a46ae48d958c8) - The React, Vue, Solid, Svelte, Qwik and Angular SDKs' published types now resolve under strict Node ESM resolution (`node16` and `nodenext`), and `@zitadel/components` exports `defaultTemplate` and `layoutChromeCss` as plain strings, so its declarations import no chunk without types.

- [#2328](https://github.com/zitadel/nextgen/pull/2328) [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1) - The packages no longer ship `.d.ts.map` files. They pointed at `src` files the packages do not publish, so an editor's go-to-definition already landed on the `.d.ts`; it still does.
- Updated dependencies [[`08a369b`](https://github.com/zitadel/nextgen/commit/08a369b1b6e2218f284df5950bf65e5249091ea0), [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9), [`b8fb271`](https://github.com/zitadel/nextgen/commit/b8fb271bacc623010daedf8d2b019fba5b374171), [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5), [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19), [`65e1b78`](https://github.com/zitadel/nextgen/commit/65e1b7834326cfdd82e366df33df026769bf07af), [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1)]:
  - @zitadel/config@0.2.0

## 0.1.0

### Minor Changes

- [#2155](https://github.com/zitadel/nextgen/pull/2155) [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1) Thanks [@fforootd](https://github.com/fforootd)! - The password step of `<zitadel-login>` now shows the account it signs in to, with a "Use another account" link that goes back to the step where the email was typed. Templates ejected with `zitadel branding eject` before this release keep their markup; eject again to get the account row.

### Patch Changes

- [#2199](https://github.com/zitadel/nextgen/pull/2199) [`5680eb7`](https://github.com/zitadel/nextgen/commit/5680eb76a273b722456d567f94554e828bcf55e9) Thanks [@mridang](https://github.com/mridang)! - Generate and publish a `custom-elements.json` manifest describing every
  `zitadel-*` and `zl-*` element's attributes and events, exposed through the
  package's `customElements` field so editors and framework tooling can discover
  the elements' surface.

- [#2090](https://github.com/zitadel/nextgen/pull/2090) [`e3cd8f8`](https://github.com/zitadel/nextgen/commit/e3cd8f81111f3298b5635e31ab3c63a2ce293707) Thanks [@mridang](https://github.com/mridang)! - `<zitadel-login>` no longer dispatches `zitadel-flow-input` for a password or one-time-code field, so wiring `onFlowInput` to logging or analytics cannot capture what a visitor types there. Other fields dispatch as before. The atoms' internal `zl-input`, `zl-change` and `zl-passkey-result` events are no longer composed, so they stay inside the widget.

- [#2175](https://github.com/zitadel/nextgen/pull/2175) [`be96308`](https://github.com/zitadel/nextgen/commit/be96308eec43f3ffe04a62fd414a18ea2b1ccb21) Thanks [@fforootd](https://github.com/fforootd)! - `<zitadel-login>` now falls back to your `en` entries in `locales` for any text
  the visitor's language has none for. A step you labelled only in English reads
  in English for every visitor instead of showing raw keys, and visitors in a
  language without built-in texts, such as French, see the English texts you
  changed. Built-in German and Italian translations still win over your English;
  add `de` or `it` entries to change those.

- [#2155](https://github.com/zitadel/nextgen/pull/2155) [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1) Thanks [@fforootd](https://github.com/fforootd)! - `<zitadel-login>` shows a spinner only on the button that was used: following the "Sign up" or "Sign in" link no longer spins the "Continue" button, and a secondary button such as "Use a passkey" now shows its own progress.

- [#2178](https://github.com/zitadel/nextgen/pull/2178) [`3b206b2`](https://github.com/zitadel/nextgen/commit/3b206b2453cabf4da6840396f2be0e96b4ede8fa) Thanks [@mridang](https://github.com/mridang)! - The widgets now wait for their listeners before they navigate. The detail of `zitadel-flow-redirect`, `zitadel-flow-complete` and `zitadel-signout` carries a `waitUntil(promise)` function; the widget navigates once every promise a listener passed has settled, or after two seconds, and at once when none was passed. The React, Solid, Svelte and Qwik wrappers forward each callback's returned promise to `waitUntil`, so an async or lazily loaded handler runs before the page unloads; the Vue and Angular wrappers expose `waitUntil` on the event detail for a handler to call itself.
- Updated dependencies [[`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1)]:
  - @zitadel/config@0.1.0

## 1.0.0-alpha.28

### Minor Changes

- [#2114](https://github.com/zitadel/nextgen/pull/2114) [`4efca9c`](https://github.com/zitadel/nextgen/commit/4efca9c361ecf7d7806d6147ca3e2e6a31241e23) Thanks [@peintnermax](https://github.com/peintnermax)! - `@zitadel/components/tokens` also re-exports `tokensCss` and `THEME_SELECTORS`
  from `@zitadel/design-tokens`, so a consumer can read the light side's values,
  which the `tokens` object does not hold.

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

### Patch Changes

- [#2099](https://github.com/zitadel/nextgen/pull/2099) [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74) Thanks [@mridang](https://github.com/mridang)! - Importing `@zitadel/components` no longer throws `HTMLElement is not defined` on edge runtimes. When `browser` is active together with `workerd`, `worker` or `edge-light`, the package root now resolves to an entry that never loads Lit and keeps the locales (`businessLocales` included), tokens, branding helpers, the attribution markup and the flow API client. The elements are not in that entry, so import them only in code that runs in a browser.

- [#2150](https://github.com/zitadel/nextgen/pull/2150) [`437c7f1`](https://github.com/zitadel/nextgen/commit/437c7f127395ac45c8b014948c627516c1f9b4af) Thanks [@fforootd](https://github.com/fforootd)! - `<zitadel-login>` and `<zitadel-session>` no longer load Arimo from Google Fonts
  by default, so an unbranded sign-in page sends no visitor data to a font CDN.
  Without a branding `typography.font_url` the login renders in Arimo where the
  browser already has it and in the system font otherwise; set `font_url` (on a
  `variant="page"` login) or load a face in your app to choose one. The server's
  hosted login page now serves Arimo from its own origin.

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

- Updated dependencies [[`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf), [`21ac783`](https://github.com/zitadel/nextgen/commit/21ac783d40f0480d93aaea550eb938e8f98a96dd), [`b53ef49`](https://github.com/zitadel/nextgen/commit/b53ef494bce234fc3f1e54c6cb4bd0cf288423c5)]:
  - @zitadel/config@1.0.0-alpha.28

## 1.0.0-alpha.27

### Patch Changes

- [#2055](https://github.com/zitadel/nextgen/pull/2055) [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d) Thanks [@fforootd](https://github.com/fforootd)! - Signing in after a protected route sent you to the login page now takes you back to that route. The middleware of `@zitadel/sdk-next`, `@zitadel/sdk-nuxt` and the other server SDKs sends a signed-out visit to `/login?next=<path>`, and `<zitadel-login>` now returns to that path after sign-in instead of always going to its `post-sign-in-url`, which pages generated by `zitadel setup` set to `/profile`. Only a path on the login page's own origin is followed: a `next` that is a full URL, starts with `//`, or contains a backslash or a control character is ignored, and the widget goes to `post-sign-in-url` as before. Pages that use `next` for something of their own can keep the old behavior with `force-post-sign-in-url` on the element, or `forcePostSignInUrl` on every SDK's `ZitadelLogin`.

- Updated dependencies []:
  - @zitadel/config@1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#1916](https://github.com/zitadel/nextgen/pull/1916) [`66ad8b6`](https://github.com/zitadel/nextgen/commit/66ad8b6a3b2bc42ea8e4678940b686a15a1555ea) Thanks [@mridang](https://github.com/mridang)! - Accept the project's publishable key as a new `publishable-key` attribute, so a widget configured from server-rendered markup sends its first request already authenticated.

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

- [#1514](https://github.com/zitadel/nextgen/pull/1514) [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9) Thanks [@grvijayan](https://github.com/grvijayan)! - A step with `on_success: create_user_with_sso` now creates the user from a sign-in provider's identity. When `sso_user_not_found` routes an unlinked identity to this step, the step is prefilled with the provider's claims. Its submit creates the user from the submitted values and the claims the step does not show, links the provider account, and signs the user in. A password field on the step stores the password with the user. A claim that fails its property is left out. A changed unique value the provider verified is refused with `error.sso_verified_unique_value_changed`. A submitted unique value another user holds binds that user and routes `user_already_exists`. A taken value with no owner to bind gives `error.user_already_exists`. Values that fail the user schema only together give `error.sso_user_invalid`, and a required property the step does not collect gives `error.sso_user_cannot_be_created`. The login components translate the four new errors in English, German and Italian. The create flow and submit responses document more of the error codes they can return.

- [#1538](https://github.com/zitadel/nextgen/pull/1538) [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be) Thanks [@grvijayan](https://github.com/grvijayan)! - A step field can now carry `read_only`. On a step with `on_success: create_user_with_sso`, the engine sets it on a field prefilled from a unique claim the provider verified, because the submit refuses a changed value. `<zl-field>` gains a `readonly` attribute that renders the value read-only and still submits it, and the shipped login templates pass it through on text fields. A select field ignores `read_only`, as does a template that leaves it out, and the submit still refuses the change.

### Patch Changes

- [#1730](https://github.com/zitadel/nextgen/pull/1730) [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57) Thanks [@fforootd](https://github.com/fforootd)! - The `zitadel-cli` agent skill now points agents at the sign-out button that apps generated by `zitadel setup` actually render, `zitadel-session-logout` inside `<zitadel-session>`, instead of `<zitadel-logout>`'s `.signout-btn`, which those apps don't render, and describes `typography.font_url`, which it said could not be set yet. It also says where `next_commands` sits in the JSON envelope, and tells agents to always pass `@alpha`, because bare `npx @zitadel/cli` runs an early `0.0.0` build. The `@zitadel/components` README now lists the sign-out hooks of `<zitadel-session>` and says how to reach the sign-out button of `<zitadel-logout>`, which has none.

- [#1965](https://github.com/zitadel/nextgen/pull/1965) [`40470cc`](https://github.com/zitadel/nextgen/commit/40470ccc49759e091c72e103430df0e035dc1f9e) Thanks [@mridang](https://github.com/mridang)! - The READMEs and agent skills now explain what to do when an app server-renders the widgets: mount them on the client only, after hydration, or, where the SDK wrapper writes the project id and proxy path as attributes (React, Solid, Svelte), pass them as strings instead of a `project` object; the Vue, Angular and Qwik wrappers set them as element properties, so those pages point to client-only mounting or a raw `<zitadel-login>` element.

- [#1681](https://github.com/zitadel/nextgen/pull/1681) [`cba30e6`](https://github.com/zitadel/nextgen/commit/cba30e6df9d61cf399c9d3f7288d21e97c63dd88) Thanks [@grvijayan](https://github.com/grvijayan)! - When a flow step does not wire an outcome such as `user_not_found`, `<zitadel-login>` now shows a translated message instead of the outcome name, in every supported locale.

  The `step.error` value in the flow API changes with it. An unwired outcome now sends `error.user_not_found` for an unknown identifier, `error.user_already_exists` for an identifier of an existing account, `error.sso_user_not_found` for a provider account without a user, and `error.outcome_unhandled` for any other outcome. A value taken at account creation also sends `error.user_already_exists`. A custom login UI that checks `step.error` for an outcome name must check for these keys instead, and a custom message catalog needs entries for them.

  On a sign-up step that does not wire `user_already_exists`, the flow also clears the existing account it found. A corrected identifier starts clean, and a new passkey attempt cannot register on that account.

- [#373](https://github.com/zitadel/nextgen/pull/373) [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7) Thanks [@mridang](https://github.com/mridang)! - `<zitadel-login>` now applies flow-defining config that arrives after it upgrades. It used to start its flow exactly once, from its first render, and ignore later changes — but a server-rendered widget can upgrade before its framework hands it config (Qwik resumes markup without re-running refs; React sets properties in a layout effect after hydration). That left a permanent "requires a configured project" error, or a sign-in flow on a register page. A change to `project`, `project-id`, `proxy-path`, `url`, `purpose` or `flow-name` now starts a fresh flow, but only until the visitor submits a step, so a framework re-binding its props never throws away their progress.

- [#1421](https://github.com/zitadel/nextgen/pull/1421) [`7fbd942`](https://github.com/zitadel/nextgen/commit/7fbd942580560ccab74d3fdd19b3e1eb6d922ee7) Thanks [@bastionstack](https://github.com/bastionstack)! - Tighten the login atoms. `<zl-field>` restores its initial `value` on form reset, as `<zl-select>` and `<zl-checkbox>` do, and takes an `aria-label` for inputs with no visible label. `<zl-alert>` lists its `detail` and `link` parts and slots in its manifest, so `<zitadel-login>` forwards them as `alert-detail` and `alert-link`. The package root exports `ZlPasskey`, `zlPasskeyManifest`, the passkey event detail types, `ZlFieldInputDetail`, `ZlSubmitDetail` and `SHIPPED_ICON_NAMES`, and `addEventListener` is typed for every `zl-*` event. The passkey pending status and its cancel button are spaced apart, the `<zitadel-logout>` menu takes its shadow and sizes from the design tokens, and the hosted login page's "Try again" button has its fill. Every input atom resets and restores through its `formValue`, so text a password manager writes straight into the native input clears on reset too, and an enclosing `<fieldset disabled>` disables the atoms as it does native controls.

- [#1956](https://github.com/zitadel/nextgen/pull/1956) [`bdfca75`](https://github.com/zitadel/nextgen/commit/bdfca75531cd27245da2056b0d048723be012820) Thanks [@mridang](https://github.com/mridang)! - The README and Agent Skill install commands now name the `@alpha` dist-tag (`pnpm add @zitadel/sdk-react@alpha`). Without it, npm installs an old preview from `latest` instead of the current release.

- [#1987](https://github.com/zitadel/nextgen/pull/1987) [`02c751f`](https://github.com/zitadel/nextgen/commit/02c751fc59b542e1c9ac6081875a91aa03bc0cbc) Thanks [@mridang](https://github.com/mridang)! - `<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` now keep their own default when a property is set to `undefined` or `null`, or when its attribute is removed. Before, `heading`, `logoutLabel`, `variant`, `theme`, `lang`, `suppressHeader` and `suppressPasswordToggle` took the blank value, so a framework wrapper that passed an unset prop rendered an empty title or lost the widget's default variant. Supplied values, including an empty string, are unchanged.

- [#1938](https://github.com/zitadel/nextgen/pull/1938) [`9564ecf`](https://github.com/zitadel/nextgen/commit/9564ecf403a6e3383c7bf2215708e897aed1f124) Thanks [@mridang](https://github.com/mridang)! - Every SDK's `ZitadelLogin` now takes `resumeFlowId`, documented in its README, so a page can resume an existing sign-in flow (for example one kept across a reload) without reaching for the element. Clearing it, or passing `null` or an empty string, on `<zitadel-login>` now means "no handle" in every framework, which falls back to the `flow` query parameter as before.

- [#1845](https://github.com/zitadel/nextgen/pull/1845) [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596) Thanks [@fforootd](https://github.com/fforootd)! - Update dependencies that have published security advisories. The server picks
  up the HTTP/2 and gRPC denial-of-service fixes, the OpenTelemetry exporter fixes
  (the log exporter's TLS settings, endpoint URLs in logs) and the
  `golang.org/x/crypto` SSH fixes. `@zitadel/cli` now requires `undici` 7.29.1 or
  later and `@zitadel/components` DOMPurify 3.4.16 or later, and the optional
  `@faker-js/faker` peer of `@zitadel/api` moves to `^10.5.0`.

- [#1552](https://github.com/zitadel/nextgen/pull/1552) [`b3b0b28`](https://github.com/zitadel/nextgen/commit/b3b0b2888f0e64a4805f373a9835d8dc853add84) Thanks [@bastionstack](https://github.com/bastionstack)! - `<zitadel-session>` draws its "Signed in as" title at the same size and weight as the sign-in card's title.

- [#1680](https://github.com/zitadel/nextgen/pull/1680) [`13042d8`](https://github.com/zitadel/nextgen/commit/13042d8957738091ac428f28c7191f9b2e912697) Thanks [@livio-a](https://github.com/livio-a)! - A password submitted on a sign-in step with no user to check it against now re-renders the step with `error.sign_in_first` instead of failing with an API error. This happens on the `sso-conflict` step after going back to it from `sign_in`, or when a flow reaches it without binding the colliding user. A sign-in password is no longer kept in the flow state once it has been checked, or when there is no user to check it against. The login components translate the new error in English, German and Italian.

- [#1764](https://github.com/zitadel/nextgen/pull/1764) [`c095aa3`](https://github.com/zitadel/nextgen/commit/c095aa334f77b5b59b6f72baae22703cd7c5369d) Thanks [@mridang](https://github.com/mridang)! - A login step that offers sign-in providers now asks for `<step>.description.sso`
  instead of `<step>.description`, and the password step says "Enter your password
  or continue with your sign-in provider". A user who signed up with a provider
  no longer reads "Enter your password" above the provider buttons for an account
  with no password. Every other step has no wording of its own and shows its plain
  description. If you override a step's description in `locales` but not its `.sso`
  variant, your text is shown whether or not the step offers providers.

- [#1535](https://github.com/zitadel/nextgen/pull/1535) [`3301e90`](https://github.com/zitadel/nextgen/commit/3301e90778a633b6d900a8ca427944f9e0b996d8) Thanks [@mridang](https://github.com/mridang)! - Fix the spacing on a completed login step (the "You're signed in" terminal screen): the centred heading no longer sits flush against the action buttons. The terminal card kept a zero gap intended for a body-less screen, which collapsed the space once the empty field group was hidden; it now uses the card's standard heading-to-content gap.

- Updated dependencies [[`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`c98df9c`](https://github.com/zitadel/nextgen/commit/c98df9c779cac941333ad7a6b361fcbde04cca7e), [`3f55e42`](https://github.com/zitadel/nextgen/commit/3f55e42ec5a86f2a335b39639414faa2864e292c), [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b), [`e49233f`](https://github.com/zitadel/nextgen/commit/e49233fd536fd1504242ff458a19af55d4d2a09e), [`70dae57`](https://github.com/zitadel/nextgen/commit/70dae57fd8b4256a6be18f69deb633676f25b923)]:
  - @zitadel/config@1.0.0-alpha.26

## 1.0.0-alpha.25

### Minor Changes

- [#1287](https://github.com/zitadel/nextgen/pull/1287) [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b) Thanks [@mridang](https://github.com/mridang)! - Render the identity providers a login step offers. A new `<zl-sso-providers>` atom draws one button per entry in the step's `sso_providers`, choosing one submits the reserved `sso` action with that connection's id, and the orchestrator follows the `redirect_url` the engine answers with — a new `zitadel-flow-redirect` event, kept separate from `zitadel-flow-complete` because nobody is signed in yet and the flow resumes when the provider returns. Every SDK forwards it, as `onFlowRedirect` in React, Solid and Svelte, `flowRedirect` in Vue and Angular, and `onFlowRedirect$` in Qwik. The atom is driven entirely by the step's data: a mark is looked up by the connection's `template` (Google ships one), and a template without one still gets a working button rather than a wrong logo, which is what a tenant's own OIDC connection will always look like. Copy for the provider buttons and for the `register-sso` and `sso-conflict` steps is added to every builtin locale, and `applySsoProviders()` in the mock API package lets a test or playground offer providers the way a project that ran `zitadel sso enable` does. The shipped `centered` and `minimal` designs carry the provider block; the retired split and hero designs ([#1039](https://github.com/zitadel/nextgen/issues/1039)) do not, so a tenant still on a revision published from one of those sees no provider buttons until it moves to `centered` or `minimal`.

- [#1352](https://github.com/zitadel/nextgen/pull/1352) [`d821e91`](https://github.com/zitadel/nextgen/commit/d821e91a4f778b29a524c8a67129951795a16f8d) Thanks [@bastionstack](https://github.com/bastionstack)! - The console's branding preview runs in the selected project and shows the login in a chosen state.

  The preview now starts the flow of the project selected in the switcher rather than the console's own, so on a platform deployment it renders a customer project's flow beside that project's branding. A state selector beside the screen tabs shows the step as a visitor first sees it, with validation errors, with a submission error, loading, or on the success screen.

  `<zitadel-login>` gains `preview-state` for this. Set, the element starts the flow as usual, shows the served step in that state, and submits nothing. `preview-success-step` names the terminal step the success state paints, for a flow that does not end on the default `done`. The React `ZitadelLogin` takes both as `previewState` and `previewSuccessStep`. The terminal screen's heading is centred in its card.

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

- [#1406](https://github.com/zitadel/nextgen/pull/1406) [`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b) Thanks [@mridang](https://github.com/mridang)! - Add a per-framework Agent Skill for each SDK and `@zitadel/components`, alongside a top-level `zitadel` router skill that routes to the right one. The skills are distributed through the repo (not published to npm); a single `npx skills add zitadel/nextgen --full-depth` installs the whole set, giving a coding agent framework-specific guidance for integrating Zitadel auth into a React, Next.js, Angular, Nuxt, Vue, Solid, Svelte, or Qwik app — including existing apps the CLI can't scaffold — and for embedding the `<zitadel-login>` web component directly. Each skill is discover-first: it teaches the integration pattern and points at the installed package's own README and types for exact APIs, so it does not drift with the package version.

- [#1371](https://github.com/zitadel/nextgen/pull/1371) [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `<zitadel-login>` shows a message in English, German and Italian when a sign-in provider returns an account that has no user and the connection does not allow creating one.

  When the server answers `flow.restart_required` (for example, the provider's connection was deleted while the user was signing in), `<zitadel-login>` starts a fresh flow and tells the user to start again, instead of showing only an error. It restarts at most once in a row, so a server that keeps refusing cannot loop it.

### Patch Changes

- [#1424](https://github.com/zitadel/nextgen/pull/1424) [`4af9f8e`](https://github.com/zitadel/nextgen/commit/4af9f8ec460b3f83f11bece0d4134f0fa1d2e52e) Thanks [@mridang](https://github.com/mridang)! - Stop the `<zitadel-login>` card header flickering on every render when `suppressHeader` is left unset. An unset optional boolean reaches the element as `undefined`, which made `toggleAttribute` flip the header each commit instead of setting it; both call sites now coerce it with `=== true`.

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

- [#1342](https://github.com/zitadel/nextgen/pull/1342) [`c03400d`](https://github.com/zitadel/nextgen/commit/c03400d0a6263534a1fe862eacf198d62979230d) Thanks [@bastionstack](https://github.com/bastionstack)! - The design tokens bundled with the login components gain `--zl-gradient-red`, the design system's red gradient composed from its published stops. Nothing in the login surface reads it.

- [#1287](https://github.com/zitadel/nextgen/pull/1287) [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b) Thanks [@mridang](https://github.com/mridang)! - Resume the flow an identity-provider callback returns with. The callback finishes by navigating the browser back to the page the sign-in started on with `?flow=<id>` appended. That is a fresh page load, so nothing of the previous document survives to carry the handle, and a page that ignores the parameter starts a new flow — leaving the user on a blank sign-in screen having just signed in. `<zitadel-login>` now falls back to that parameter when `resume-flow-id` is not set, so a host page needs no code of its own for external sign-in to finish; doing it per framework would mean the same few lines in each scaffolded template, and one that forgot them would fail silently. A handle taken from the URL is not a capability: `GET /flow/{id}` only answers when the sealed flow cookie names that same id, so an id someone else put there resolves to nothing.

- [#1530](https://github.com/zitadel/nextgen/pull/1530) [`59c6e9a`](https://github.com/zitadel/nextgen/commit/59c6e9ab1f6a77c327be53bd7ffe89073f2192f2) Thanks [@mridang](https://github.com/mridang)! - Stop printing Lit's "Lit is in dev mode" notice when the components run under a test runner or browser automation.

- [#1478](https://github.com/zitadel/nextgen/pull/1478) [`9b7b4b2`](https://github.com/zitadel/nextgen/commit/9b7b4b2268b968b03752393850c28d047eca13cc) Thanks [@grvijayan](https://github.com/grvijayan)! - The `error.sso_failed` message no longer blames the provider. The same key covers configuration and server-side failures, so it now reads "The sign-in could not be completed. Please try again."

- Updated dependencies [[`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1), [`77369ca`](https://github.com/zitadel/nextgen/commit/77369ca215600478d8f56740406ce9f52cf09d00), [`c363d18`](https://github.com/zitadel/nextgen/commit/c363d1809bf2b8032178ea04e031d50cc365f71b), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`b44b907`](https://github.com/zitadel/nextgen/commit/b44b907bd50fd244440999b8386a79d132b58f1c)]:
  - @zitadel/config@1.0.0-alpha.25

## 1.0.0-alpha.24

### Patch Changes

- [#1331](https://github.com/zitadel/nextgen/pull/1331) [`8853408`](https://github.com/zitadel/nextgen/commit/88534088991a21027f7e7dd6bea1ff76fe43edf0) Thanks [@bastionstack](https://github.com/bastionstack)! - The design tokens bundled with the login components gain `--zl-container-settings`, the width of the console's settings column. Nothing in the login surface reads it.

- Updated dependencies [[`6524178`](https://github.com/zitadel/nextgen/commit/6524178cc74251da3d454451fdef45063fabce86), [`7165d73`](https://github.com/zitadel/nextgen/commit/7165d73f8d13f8f4aac94858ee5e918b5700c773)]:
  - @zitadel/config@1.0.0-alpha.24

## 1.0.0-alpha.23

### Major Changes

- [#1206](https://github.com/zitadel/nextgen/pull/1206) [`fc1bb82`](https://github.com/zitadel/nextgen/commit/fc1bb8299cd1dddde0b5490d74385576b83e4ad4) Thanks [@bastionstack](https://github.com/bastionstack)! - The login widget paints the appearance a branding revision publishes.

  An element `theme` now selects among the sides a revision publishes, and cannot reach one it did not: with a single published side the property has no effect. An embedder pinning `theme="light"` against a dark-only revision gets the dark side.

  Each theme side keeps its own colours: a light key no longer leaks into the dark surface, and the mark comes from the resolved side, so a wordmark drawn for a light card is never placed on a dark one. A revision that publishes one side renders that side only — `auto`, the visitor's operating system, and the element's `theme` property can all ask for the other one, and it is not there to give.

  `shape.radius` accepts the pixel value the contract allows, and scales the whole corner ramp in proportion rather than only the three middle steps, so `none` now squares off checkboxes and fields too. `shape.logo_scale` multiplies the logo height caps. `typography.scale` reaches the text sizes and their leading, so the multiplier changes what the surface renders at.

  `Branding` and its member types are now the wire shapes rather than a parallel client declaration. `BrandingAssets` is removed from the package's exported types, along with the `assets` block it described: `logo_dark`, `favicon` and `background_image` were only ever validated, never rendered. A per-side `theme.light.logo_url` / `theme.dark.logo_url` replaces the first, and the other two have no successor. The client-only `typography.font_family_heading` and `font_family_mono` go the same way — a revision carries one face, and a page with a licensed display face points `--zl-font-family-heading` at it directly.

### Patch Changes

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

- [#1277](https://github.com/zitadel/nextgen/pull/1277) [`85db700`](https://github.com/zitadel/nextgen/commit/85db70036625cdf6dc4560487c4f7cf6f6694a1d) Thanks [@peintnermax](https://github.com/peintnermax)! - The login widget's text fields no longer stop on the "Clear" cross when tabbing between inputs. The cross remains a pointer-only affordance; Tab now moves from one input straight to the next.

- [#1278](https://github.com/zitadel/nextgen/pull/1278) [`58c25fd`](https://github.com/zitadel/nextgen/commit/58c25fd9dd9776ab3d92a86515c879d6f4888de4) Thanks [@peintnermax](https://github.com/peintnermax)! - The console claim page reads the session once per document and no longer completes the claim on a navigation the router sees while the sign-in widget is up, so a claim link is spent exactly once and the developer sees "Project claimed" rather than "Already claimed" for their own claim.

  `<zitadel-login>` no longer calls `history.back()` to retire its back-gesture sentinel on a terminal step that navigates to `post-sign-in-url`. The traversal fired `popstate` in the host page, and a host router that reloads its route on `popstate` could see the session the handoff exchange had just created and act on it in the document about to be replaced — the console claim page spent its single-use challenge twice that way, once before the navigation and once after, and told the developer their project was already claimed. The sentinel is now retired in place with `history.replaceState`, so the host sees no navigation until the real one.

- Updated dependencies [[`40025fe`](https://github.com/zitadel/nextgen/commit/40025feb3d9a7154db7d1348043248dbd42f5d6c), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`f118796`](https://github.com/zitadel/nextgen/commit/f118796f01af9e90be00f3313f1f9fc5ab407b4b), [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8), [`84d1c4b`](https://github.com/zitadel/nextgen/commit/84d1c4b7dc636dc4439c0ee7a21eee8ecad44f36), [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9)]:
  - @zitadel/config@1.0.0-alpha.23

## 1.0.0-alpha.22

### Patch Changes

- Updated dependencies [[`c7c737a`](https://github.com/zitadel/nextgen/commit/c7c737a32dd62368161db2ab90d93af800c07198)]:
  - @zitadel/config@1.0.0-alpha.22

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

### Patch Changes

- Updated dependencies []:
  - @zitadel/config@1.0.0-alpha.21

## 1.0.0-alpha.20

### Minor Changes

- [#913](https://github.com/zitadel/nextgen/pull/913) [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b) Thanks [@bastionstack](https://github.com/bastionstack)! - The login surface is Lit-only, and the console composes shadcn/ui (ADR 055). `@zitadel/ui-react` and `@zitadel/shared-component-styles` are removed: each atom's CSS now lives beside it as `packages/components/src/atoms/zl-<atom>.css`, with the shadow-host rules merged into the same file, and `@zitadel/components` gains `IconSize`, `IconTone`, `ZITADEL_ATTRIBUTION_LOGOTYPE_SVG` and `zitadelTrustmarkInnerHtml` on its public surface. The `--zl-*` variables from `@zitadel/design-tokens` remain the only contract the two surfaces share, so nothing about theming, tenant branding, or the `part`/`exportparts` styling hooks changes. Consumers importing `@zitadel/ui-react` should compose shadcn/ui, or embed `<zitadel-login>` or the atom itself as a custom element.

- [#913](https://github.com/zitadel/nextgen/pull/913) [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b) Thanks [@bastionstack](https://github.com/bastionstack)! - feat: the sign-in and sign-up surface is rebuilt on the shadcn design language. The card, fields, buttons, alert and trustmark are re-cut to the shadcn geometry and re-keyed onto the shadcn token roles, so every colour now comes from a semantic `--zl-*` role and light mode falls out of the token layer. Form-level alerts move below the fields, forgot-password moves onto the password field's label row, and headings and labels are set in the display face. Tenant branding, the `part`/`exportparts` hooks and `suppress-header` are unchanged.

### Patch Changes

- [#913](https://github.com/zitadel/nextgen/pull/913) [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b) Thanks [@bastionstack](https://github.com/bastionstack)! - fix: the `split`, `split-right` and `hero` designs keep "Secured with Zitadel" 24px below the card, as the centred design does. It hung off the page-shell footer, which spans both panes, so the brand pane's height decided the distance — over 100px on a tall pane. Those templates now carry a `data-zl-attribution-anchor` in their form column; a template without one still uses the footer slot. The split brand pane is also smaller: `--zl-spacing-8` block padding, and an 18rem placeholder with `--zl-split-hero-max-height` tracking it at 22.5rem.

- Updated dependencies [[`0a9a5af`](https://github.com/zitadel/nextgen/commit/0a9a5afd0336382ca8ebef9c646f09acde2d7ada), [`4a8d546`](https://github.com/zitadel/nextgen/commit/4a8d546d8abd6902f2e19c50e8b980f91451bbfd), [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b)]:
  - @zitadel/config@1.0.0-alpha.20

## 0.1.0-alpha.19

### Minor Changes

- [#830](https://github.com/zitadel/nextgen/pull/830) [`35d25c3`](https://github.com/zitadel/nextgen/commit/35d25c3add44611197363ff088fc940ee3858c78) Thanks [@fforootd](https://github.com/fforootd)! - Theming and header controls for the login surface:
  - The primary button now consumes the semantic `--zl-primary` /
    `--zl-primary-foreground` pair (Figma-owned values; the previous legacy
    role tokens remain as fallback). Expect a slight visual shift on stock
    buttons; setting the pair on the host element — or
    `branding.palette.primary` / `branding.palette.on_primary`, which now
    feed both vocabularies — restyles the CTA. Hover intentionally stays on
    the legacy hover role until Figma publishes a primary-scoped hover value.
  - `branding.palette.link` finally reaches the links: card navigation,
    forgot-password, and field links consume a new `--zl-color-text-link`
    contract variable (defined by default as an alias of the existing purple
    accent, which resolves per theme). Previously the palette key recolored
    pills instead of links.
  - New `suppress-header` boolean on `<zitadel-login>` and
    `<zitadel-session>` (and a `suppressHeader` prop on every framework
    wrapper): visually hides the widget's own heading block while keeping it
    in the accessibility tree — for embeds whose page already carries the
    heading. Works with user-ejected branding templates too.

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

- [#856](https://github.com/zitadel/nextgen/pull/856) [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344) Thanks [@fforootd](https://github.com/fforootd)! - The package documentation now matches what the packages actually do. The Next and Nuxt guides drop the removed `api-base` attribute in favor of `configureZitadel()` and the `project` property; the Nuxt guide documents the Nuxt module (what `zitadel setup` wires) with its real options and the `useAuth()` / `useZitadelProject()` composables, alongside the hand-rolled middleware path with its full option set. `@zitadel/sdk-core` and `@zitadel/api` gain real documentation of their entry points, `@zitadel/config` gains a package README, and the SPA guides document the `ZitadelSession` card and point local no-proxy experiments at the local runtime's actual default port (8080). The flow-editing guide copied into `.zitadel/flows/` no longer suggests cross-flow `switch`/`pivot` transitions, which the runtime does not execute yet, and API examples use the real prefixed ID format (`proj_…`, `team_…`) instead of a retired naming scheme.

- [#870](https://github.com/zitadel/nextgen/pull/870) [`b7235f7`](https://github.com/zitadel/nextgen/commit/b7235f7a0ede460e504376974b370d3d95e0d3c6) Thanks [@fforootd](https://github.com/fforootd)! - Update DOMPurify to address sanitizer bypass vulnerabilities in `@zitadel/components`.

- [#885](https://github.com/zitadel/nextgen/pull/885) [`f1049fd`](https://github.com/zitadel/nextgen/commit/f1049fd1b07086ffd070ecdd0b2d80958efd72f2) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now pins the dev-server port in the scaffolded `dev` script for Next and Nuxt, so the app serves the port setup registered as the project's allowed origin. Previously a bare `next dev` / `nuxt dev` ignored that port and defaulted to 3000 — and Next silently moved to 3001 when 3000 was busy — so login rendered but the first submit failed with `origin "http://localhost:3000" is not allowed for this project`. The other frameworks already pinned the port in their own dev-server config (Vite's `server.port` + `strictPort`, Angular's `serve.options.port`) and are unchanged. An explicit port also turns a busy port into a loud `EADDRINUSE` instead of a silent move to a rejected origin.

  `doctor` verifies that dev script against the port recorded as the development issuer, so a script moved to another port is reported as an unapplied config edit and `doctor --fix` restores the registered port. `eject` now lists `package.json` among the edits it cannot auto-revert.

  A login that cannot start — a rejected origin being the most common cause — now reports the failure inside the login card instead of leaving a bare line of text on an otherwise empty page.

- [#873](https://github.com/zitadel/nextgen/pull/873) [`37e9cb9`](https://github.com/zitadel/nextgen/commit/37e9cb903943d34eebadfb44457872892f296823) Thanks [@fforootd](https://github.com/fforootd)! - Split-family login designs now look intentional out of the box. The brand pane renders a token-gradient placeholder panel until `branding.json` names a `logo_url`/`hero_url`, so a fresh `split`/`split-right` eject reads as a split layout instead of a lonely off-centre card. The "Secured with Zitadel" attribution now aligns under the form column in split-family designs (it previously centred across both panes) and recentres when the layout collapses to a single column on narrow containers.

- [#888](https://github.com/zitadel/nextgen/pull/888) [`11e6ab5`](https://github.com/zitadel/nextgen/commit/11e6ab57d611f4dc0f9732b958bff1302d4ea689) Thanks [@fforootd](https://github.com/fforootd)! - A `hero_url` no longer decides how tall the sign-in page is. In the `split` and
  `split-right` designs the brand pane took its height from the image, so an asset
  that is tall, square, or an SVG with no width/height of its own — the kind every
  framework scaffold ships in `public/` — stretched the pane past the viewport and
  pushed the "Secured with Zitadel" attribution below the fold. The hero now spans
  the brand pane's width with a capped height: a conventional wide banner renders
  exactly as before, and a taller asset is cropped to fit instead of growing the
  page. Set `--zl-split-hero-max-height` on the template root to raise or lower the
  cap for a design that wants a taller pane.

- [#888](https://github.com/zitadel/nextgen/pull/888) [`11e6ab5`](https://github.com/zitadel/nextgen/commit/11e6ab57d611f4dc0f9732b958bff1302d4ea689) Thanks [@fforootd](https://github.com/fforootd)! - A tall `logo_url` no longer stretches the `split` / `split-right` brand pane. The
  logo was capped in width but not in height, so a portrait lockup — a mark stacked
  above a wordmark, say — kept the height its own proportions asked for and grew the
  pane past the viewport. It is now capped in both directions and scales down whole,
  never cropped: a logo that already fit is untouched, and a small one is still shown
  at its own size rather than blown up to fill the pane. When a logo and a hero share
  the pane the logo takes the smaller header-mark cap, so the two together still leave
  the "Secured with Zitadel" badge on screen. Set `--zl-split-logo-max-height` on the
  template root if your lockup wants more room.
- Updated dependencies [[`c2888bd`](https://github.com/zitadel/nextgen/commit/c2888bdfd3c2a21fefd76a9b7fa80507d97cd88b), [`61a0eee`](https://github.com/zitadel/nextgen/commit/61a0eee0abb310a834d94b72a74f351035021be8), [`79f5ce1`](https://github.com/zitadel/nextgen/commit/79f5ce1db6b36baab85944a667072f1936880704), [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344), [`41f6a0a`](https://github.com/zitadel/nextgen/commit/41f6a0a7c60e28a9adecfa9d72b964a305f7ba3d), [`fc3d154`](https://github.com/zitadel/nextgen/commit/fc3d154f2fabb722c6f94633fd6c10bc60d0a657), [`4e04e5f`](https://github.com/zitadel/nextgen/commit/4e04e5fb2a9585669b75d2b188b0966bfb23f4e7), [`9ef7096`](https://github.com/zitadel/nextgen/commit/9ef709667f1a6f7bd5126491bf4039a34a43a792), [`37e9cb9`](https://github.com/zitadel/nextgen/commit/37e9cb903943d34eebadfb44457872892f296823), [`433f81c`](https://github.com/zitadel/nextgen/commit/433f81cffc3e3e8499c555aa45b2a45aa557916f)]:
  - @zitadel/config@0.1.0-alpha.19

## 0.1.0-alpha.18

### Minor Changes

- [#686](https://github.com/zitadel/nextgen/pull/686) [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c) Thanks [@fforootd](https://github.com/fforootd)! - New types-only `@zitadel/components/jsx` entry with React JSX declarations for `<zitadel-login>`, `<zitadel-session>`, and `<zitadel-logout>`, covering each element's full attribute/property surface plus React's standard `ref`/`key` (a `ref` resolves to the concrete element type). Reference it once (`/// <reference types="@zitadel/components/jsx" />`) to type the custom elements in TSX.

- [#686](https://github.com/zitadel/nextgen/pull/686) [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c) Thanks [@fforootd](https://github.com/fforootd)! - The built-in locale dictionaries ship neutral email copy — "Email" / "you@example.com" (de: "du@beispiel.de", it: "E-mail" / "tu@esempio.com") — instead of the business-flavored "Work email" / "you@company.com". Products that want the previous work-email framing spread the new `businessLocales` overlay over the built-in dictionary via the `locales` property. The `it` dictionary is now also exported from the package root.

- [#686](https://github.com/zitadel/nextgen/pull/686) [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c) Thanks [@fforootd](https://github.com/fforootd)! - `<zitadel-session>` is now embeddable and themable like `<zitadel-login>`: it shares the same surface contract with `variant` (default `widget` — content-sized, transparent, no font injection; `page` claims the viewport and paints the surface via its internal page shell) and `theme` (`light` / `dark` / `auto`, resolved against the variant fallback instead of hardcoding dark). `<zitadel-logout>` also resolves `theme` now instead of pinning `data-theme="dark"`. Breaking within the alpha: `<zitadel-session>` no longer renders page-like by default — dedicated signed-in routes must set `variant="page"`.

### Patch Changes

- [#259](https://github.com/zitadel/nextgen/pull/259) [`ff66683`](https://github.com/zitadel/nextgen/commit/ff66683eeb0daa3a12e7d11fed01076ac8c2ba58) Thanks [@peintnermax](https://github.com/peintnermax)! - `<zitadel-login>` maps the browser's back gesture to a step's `kind: "back"` action via a single re-armed History API sentinel entry (no URL changes). Back-navigation is gesture-only: the default template and all shipped branding designs render no visible control for the action, and the kind-based exclusion keeps it out of the generic secondary-button loop. Tenant templates can still render an explicit control from the wire action.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Emit `zitadel-flow-step` for the first step, not just for steps reached by submitting. A host app driving its own chrome from the flow step — progress indicators, headings, analytics — previously saw nothing until after the visitor's first submit; `startFlow()` now announces the applied step exactly as `submit()` does.

  Scope the compact brand header's height cap to images. `.zl-split__compact` is shared by the split designs' `<img>` logo and the hero design's `<p>` text fallback, so the 2.5rem cap meant for a logo clipped tenant-edited brand copy the moment it wrapped. Both image caps (2.5rem logo, 6rem hero banner) are now `img`-qualified so they resolve by source order, and the text fallback gets full width plus safe wrapping.

  Documents and pins the host-page styling contract: a plain `zitadel-login { --zl-*: … }` rule in the embedding app's own stylesheet reaches the atoms' internal shadow roots and outranks both the design-system defaults and the tenant's server-side branding, per the CSS cascade's encapsulation-context step. No behaviour change — it already worked — but it is now a covered contract rather than an accident, which also fixes it in place as a constraint on how the orchestrator may express token defaults.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Expose `--zl-page-min-height` so host pages can size the embedded login widget to content (`auto`) instead of the default full-viewport page shape; releases both the orchestrator mount and the `zl-page-shell` atom.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Add the `hero` landing design, a mobile compact brand header for split-family designs, split layout knobs (`--zl-split-columns`, `--zl-split-align`, `--zl-split-brand-mobile`), and a warn-once console signal for missing text keys.

- [#818](https://github.com/zitadel/nextgen/pull/818) [`310014f`](https://github.com/zitadel/nextgen/commit/310014f1ec8df441b161d12bb01658d27aa1f478) Thanks [@bastionstack](https://github.com/bastionstack)! - `theme="light"` now paints every part of the login surface, not just its resting colours. Hover, pressed and focus states on buttons, fields and selects re-theme with the mode, the card keeps a visible edge, and the attribution pill follows the light palette. Dark mode is unchanged.

  Three semantic tokens carry the interactive states: `--zl-color-surface-hover-strong`, `--zl-color-surface-hover-subtle` and `--zl-color-border-hover`. Surfaces should reach for these rather than the raw `--zl-color-gray-*` ramp, which is mode-independent by design and keeps its dark shade on a light page.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Ship a real light theme. The legacy `--zl-color-*` tokens the auth atoms consume are now authored as `{ dark, light }` pairs and emitted into the `[data-theme="light"]` block, so switching modes actually repaints surfaces, text, borders, icons, and the focus ring — previously that block only carried the shadcn namespace, and light mode resolved correctly while every surface stayed dark. `<zitadel-login>` gains a `theme` property (`light | dark | auto`); resolution runs element property → `branding.theme.mode` → variant default, where a `page` stays dark (the design system's primary surface) and an embedded `widget` follows `prefers-color-scheme` instead of forcing a dark card onto a light host page.

- [#404](https://github.com/zitadel/nextgen/pull/404) [`ca91e8f`](https://github.com/zitadel/nextgen/commit/ca91e8f0368a59f9b96df2f380ec708b3b678f6c) Thanks [@vitorbari](https://github.com/vitorbari)! - Login flow: enforce required fields client-side and show inline errors on every control.
  - Submit-type `<zl-button>` now delegates to the form, so the primary action
    can't bypass validation; non-submit buttons keep emitting `zl-submit` for
    ungated navigation (back, skip, passkey, sign-in/register switch).
  - On submit the orchestrator checks the step's `required` fields via each atom's
    live `formValue` (so autofill that skipped `input` events is still seen) and
    surfaces an empty one through the server's own `error.<field>_required`
    dialect — styled and localised exactly like a backend rejection, with no
    native validation bubble. Checkboxes are excluded: a rendered checkbox always
    submits a real boolean (`false` when unticked), so a must-accept boolean is a
    schema concern (`const: true`), keeping browser and API clients aligned.
  - Field errors render inline under every control type, not just email/password:
    `<zl-select>` and `<zl-checkbox>` gained an `error` / `invalid` contract (with
    React `Select` / `Checkbox` parity, including a generated fallback id so the
    error stays wired to the control via `aria-describedby`). Selected values and
    checkbox states survive an error re-render.

- [#404](https://github.com/zitadel/nextgen/pull/404) [`ca91e8f`](https://github.com/zitadel/nextgen/commit/ca91e8f0368a59f9b96df2f380ec708b3b678f6c) Thanks [@vitorbari](https://github.com/vitorbari)! - Login flow: render and submit `select` and `checkbox` user-schema fields.
  - The default template renders `select` / `checkbox` field types as
    `<zl-select>` / `<zl-checkbox>`.
  - `<zl-select>` / `<Select>` are agent-first: a real native `<select>` is the
    operable, accessible, automatable control, with the Figma-styled trigger kept
    as a pointer-only visual layer. Screen readers, keyboard users, password
    managers and automation drivers can now pick an option (e.g. enum schema
    fields during CLI-driven registration).
  - The orchestrator captures every input atom through a uniform `formValue`
    contract, so `<zl-select>` and `<zl-checkbox>` submit the right shape: a
    checkbox as a real JSON boolean, a select as its chosen enum member, with
    empty enum values omitted so an untouched optional select isn't rejected by
    the server's enum check.
  - The leading placeholder row drops any empty-valued member the schema enum
    itself lists, so no duplicate empty option is rendered.
  - The styled popup closes on `Escape` for pointer users (keyboard users already
    get this from the native `<select>`).
  - The `{% mandatory_gates %}` safety net recognises `<zl-select>` /
    `<zl-checkbox>`, so a required select or checkbox no longer gets a duplicate
    generic text field appended.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Forward atom CSS Shadow Parts through `<zitadel-login>`: host pages can now restyle atom internals with `zitadel-login::part(<atom>-<part>)` (e.g. `field-input`, `button-root`); the mapping is derived from the atom manifests and stamped on every render, covering gate-patched atoms too.

- [#593](https://github.com/zitadel/nextgen/pull/593) [`6394228`](https://github.com/zitadel/nextgen/commit/6394228f61426eed4bd28d0df781a98b42a9ac95) Thanks [@fforootd](https://github.com/fforootd)! - Security: update DOMPurify in `@zitadel/components` and gRPC in `@zitadel/server`, and refresh vulnerable workspace dependencies tracked by Dependabot.

- [#660](https://github.com/zitadel/nextgen/pull/660) [`1395911`](https://github.com/zitadel/nextgen/commit/1395911519a40ceb4e06e8b68729376553d2768d) Thanks [@fforootd](https://github.com/fforootd)! - Update `liquidjs` to 10.27.2. 10.27.1 charges the `pop` filter against
  `memoryLimit` (CVE-2026-55575); 10.27.2 extends that accounting to the
  `join`, `json`, and `inspect` filters.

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

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Flip `<zitadel-login>` to widget-first: the default `variant="widget"` is content-sized, transparent through every layer, injects no default font into the host document, and never steals focus on load — the embedding app owns the page. Dedicated login routes (hosted shell, scaffolded pages) opt into the previous full-page behavior with `variant="page"`. Split-family responsive chrome now keys off the widget's own width via container queries (baseline 2023 browsers), the hero design ships neutral placeholder copy instead of fabricated claims, and split tenants with only a `hero_url` keep a compact banner fallback on narrow widths.

- [#716](https://github.com/zitadel/nextgen/pull/716) [`65da8b1`](https://github.com/zitadel/nextgen/commit/65da8b18b8a1af4e484d7cf494f8142f0539fb41) Thanks [@fforootd](https://github.com/fforootd)! - fix: `variant="widget"` no longer pads around the card. The internal page shell kept its full-page padding chrome (52px vertical at desktop widths) in widget mode, so `<zitadel-login>`/`<zitadel-session>` embedded in an app's own container rendered with dead space above and below the card — a 682px host around a 514px card. Widget mode now sheds the shell padding along with the background and viewport sizing it already dropped, making the host box hug the card as the content-sized embedding contract promises. The shipped `minimal` branding design sheds its pane padding the same way (it has no card, so that padding was page chrome too); the split designs' pane padding is part of their composition and intentionally stays. `variant="page"` is unchanged everywhere.

- Updated dependencies [[`ff66683`](https://github.com/zitadel/nextgen/commit/ff66683eeb0daa3a12e7d11fed01076ac8c2ba58), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8), [`418457f`](https://github.com/zitadel/nextgen/commit/418457f7407c712f3ff02b30df014fbf12e03d23), [`1395911`](https://github.com/zitadel/nextgen/commit/1395911519a40ceb4e06e8b68729376553d2768d), [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80), [`2cf426e`](https://github.com/zitadel/nextgen/commit/2cf426e0bbe9d27059d748f16272bd1674408dc0), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c)]:
  - @zitadel/config@0.1.0-alpha.18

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

- [#543](https://github.com/zitadel/nextgen/pull/543) [`a0b39a1`](https://github.com/zitadel/nextgen/commit/a0b39a119408a6fa02e8e1e45ebd5dd14b96c01b) Thanks [@fforootd](https://github.com/fforootd)! - Automation hooks for auth-method credential fields are now method-named,
  matching what the docs have always promised: a flow field named
  `x-auth-methods#password` renders `data-testid="zitadel-field-password"`
  and `zitadel-input-password` instead of leaking the raw field name into
  the hooks. The `name` attribute (the wire/form key) is unchanged.
  Scripts that targeted the raw `zitadel-field-x-auth-methods#password`
  form must switch to the documented method-named hooks.

## 0.1.0-alpha.16

### Patch Changes

- [#495](https://github.com/zitadel/nextgen/pull/495) [`e4d55d2`](https://github.com/zitadel/nextgen/commit/e4d55d22c64d28a19597718417af6447a66a5852) Thanks [@fforootd](https://github.com/fforootd)! - Fix the duplicate "Continue with passkey" button: flow responses no longer embed a stale copy of the default login template. The login widget renders the up-to-date template bundled with `@zitadel/components`, which also brings checkbox/select field rendering and the empty-subtitle guard to real flows. A tenant-provided `branding.liquid_template` still takes precedence.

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

- [#496](https://github.com/zitadel/nextgen/pull/496) [`754c7f6`](https://github.com/zitadel/nextgen/commit/754c7f6d8b970438a5ffa2c5c57ef72a2b5ed657) Thanks [@fforootd](https://github.com/fforootd)! - Custom flow steps no longer render a raw `<step>.action.back` key on the back
  button: the `| t` filter now falls back to a generic `action.back` entry
  (shipped in en/de/it) when a step-specific key is missing. Step-specific keys
  still win when defined.

- [#497](https://github.com/zitadel/nextgen/pull/497) [`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87) Thanks [@fforootd](https://github.com/fforootd)! - The passkey origin-allowlist rejection now names the allowed origins (e.g. `origin "http://127.0.0.1:3000" is not allowed for this project (allowed: http://localhost:3000)`), and `<zitadel-login>` surfaces the server's error message instead of a generic "returned 400". `@zitadel/api` exports the new `apiErrorMessage` helper for extracting the server error envelope from an `ApiError`.

- [#524](https://github.com/zitadel/nextgen/pull/524) [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19) Thanks [@fforootd](https://github.com/fforootd)! - The login form now shows a "Waiting for your passkey…" status with a Cancel
  button while a WebAuthn ceremony is in flight; cancelling aborts the ceremony
  and returns to the step with the fallback actions usable. Ceremony timeouts get
  their own copy (`error.passkey_timeout`) instead of reading as cancellations,
  and the cancelled copy no longer says "setup" for login ceremonies.
  `<zl-passkey>` emits a new `zl-passkey-started` event and accepts
  `pending-label`, `cancel-label`, and `silent` attributes. Step error banners
  are dismissible and clear as soon as the user edits a field (the edited
  field's inline error clears too); errors reappear only if the server
  re-reports them.

- [#500](https://github.com/zitadel/nextgen/pull/500) [`69b6b6a`](https://github.com/zitadel/nextgen/commit/69b6b6a0fa934cbbd81deba46192b3b1346612a8) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now asks "How should users sign in?" and scaffolds the
  matching schema+flow preset: `password-first` (today's default) or
  `passkey-first` (a one-tap passkey on the login entry step with an
  email → password fallback path, passkey-primary registration, and email
  kept required so the fallback always works). Non-interactive and scripted
  runs use `--preset`; the choice is recorded in `zitadel.json`. Presets are
  named bundles under `@zitadel/config` (the mechanism behind app-type
  selection, [#448](https://github.com/zitadel/nextgen/issues/448)) and are hygiene-tested: every bundle must pass the flow
  validator and resolve every text key in every builtin locale.

## 0.1.0-alpha.15

### Patch Changes

- [#486](https://github.com/zitadel/nextgen/pull/486) [`f45d47c`](https://github.com/zitadel/nextgen/commit/f45d47c5850edc83a55b5ad7364a59ffac4fd37c) Thanks [@fforootd](https://github.com/fforootd)! - Fix the default login template rendering two passkey buttons when the flow marks the passkey action as primary.

## 0.1.0-alpha.14

### Minor Changes

- [#443](https://github.com/zitadel/nextgen/pull/443) [`ea193dc`](https://github.com/zitadel/nextgen/commit/ea193dc0fabdf3c49fa9c3e3bae4cf242001d630) Thanks [@bastionstack](https://github.com/bastionstack)! - Add a post-sign-in `<zitadel-session>` "signed in as" card: a dedicated element exposed through every SPA SDK and re-exported from sdk-next. CLI scaffolds now render it as the post-sign-in `/profile` page (with a Logout action) across all frameworks. Identity is read from `GET /sessions/me`, preferring `name` then `email` then `user_id`.

  `<zitadel-logout>` now sources its identity from the same `getMySession` operation instead of the `__nextgen_display` cookie, so both signed-in surfaces work against the real backend. Both components route their `getMySession`/`revokeMySession` calls through the shared `api-client` wrappers that enforce `credentials: "include"`.

### Patch Changes

- [#453](https://github.com/zitadel/nextgen/pull/453) [`54dcc87`](https://github.com/zitadel/nextgen/commit/54dcc87084dd2d2b8314d08221354683bae64c6b) Thanks [@vitorbari](https://github.com/vitorbari)! - Add back navigation to interactive flows. The engine injects a `back` action on rendered step responses when there's a step to return to, and clears the back stack past irreversible mutations (user creation, passkey registration) and at flow termination.

## 0.1.0-alpha.13

### Patch Changes

- [#417](https://github.com/zitadel/nextgen/pull/417) [`b574f3a`](https://github.com/zitadel/nextgen/commit/b574f3a6e6122439fadd6f971b73a61b8554f293) Thanks [@fforootd](https://github.com/fforootd)! - Label passkey registrations with collected identifiers and request discoverable credentials while keeping WebAuthn user handles opaque.

## 0.1.0-alpha.12

### Minor Changes

- [#390](https://github.com/zitadel/nextgen/pull/390) [`2c32a90`](https://github.com/zitadel/nextgen/commit/2c32a90b41bdc7da736a2c3be0e8e851dbe59333) Thanks [@bastionstack](https://github.com/bastionstack)! - Add the `Checkbox` and `Select` atoms in both renderers, and render the
  `checkbox` and `select` field types in the orchestrator.
  - `@zitadel/components`:
    - New form-associated `<zl-checkbox>` Lit atom (Figma `Checkbox` `4387:460`,
      `Checkbox / With Label` `6634:1868`): optional `label` (or default slot),
      `checked` / `disabled` / `required` / `value` / `name`, a `zl-change` event,
      and full form participation (`setFormValue` / `setValidity` / reset / focus
      delegation).
    - New form-associated `<zl-select>` Lit atom (Figma `Dropdown` `4397:4816`,
      `Input text` `4397:4098`): a select-only combobox following the WAI-ARIA
      pattern with keyboard navigation. Options accept either a JS array
      (`.options`) or a JSON `options` attribute; `value` / `placeholder` /
      `disabled` / `required` and a `zl-change` event.
    - New `chevron-down` icon.
    - Both atoms registered in the manifest registry.
    - Orchestrator: the default Liquid template now renders `select` and
      `checkbox` field types as `<zl-select>` / `<zl-checkbox>`; select options
      are built from the field's `validation.enum` via a new `selectOptions`
      filter.
  - `@zitadel/ui-react`: new paired `<Checkbox>` and `<Select>` React components
    that mirror the Lit atoms' DOM and share their surface CSS.

  Shared `checkbox.css` and `select.css` (+ their `lit/*-host.css`) were added to
  `@zitadel/shared-component-styles`. No new design tokens were required.

### Patch Changes

- [#337](https://github.com/zitadel/nextgen/pull/337) [`237c3c7`](https://github.com/zitadel/nextgen/commit/237c3c73a319e74c1411e3b04a1bb1a0e9d91051) Thanks [@bastionstack](https://github.com/bastionstack)! - Scaffolded app pages now enforce the dark surface the Zitadel widgets are designed for (`color-scheme: dark`, `#0f0f11`), instead of following the OS light/dark setting — across every framework template (`next`, `react`, `vue`, `angular`, `nuxt`, `solid`, `svelte`, `qwik`). This fixes the inconsistency where the `<zitadel-logout>` avatar (and other non-widget chrome, e.g. the `/profile` view) rendered on a white background while `<zitadel-login>` enforced its own dark surface.

  Removed misleading field hints from the login component locales (`en`, `de`, `it`): the password "include a symbol and number" hint (only `minLength` is enforced server-side) and the `YYYY-MM-DD` date-of-birth hint (native `<input type="date">` localizes its own format and submits ISO). A dynamic, validation-rule-driven hint is tracked in [#251](https://github.com/zitadel/nextgen/issues/251).

## 0.1.0-alpha.11

### Minor Changes

- [#309](https://github.com/zitadel/nextgen/pull/309) [`0b81768`](https://github.com/zitadel/nextgen/commit/0b8176857395d25c95343b5b320d074e0ba2c102) Thanks [@bastionstack](https://github.com/bastionstack)! - Load the design-system brand font (Arimo) by default in `<zitadel-login>` so the
  auth UI paints the brand face even when the server returns no branding; headings
  render in bold Arimo. Tenant `branding.font_url` still overrides it. Exposes
  `applyDefaultFont` and `DEFAULT_BRAND_FONT_HREF` so deployments can self-host the
  default face.

## 0.1.0-alpha.10

### Patch Changes

- [#328](https://github.com/zitadel/nextgen/pull/328) [`acb5b54`](https://github.com/zitadel/nextgen/commit/acb5b549386efcc5ede005871b145c1cd0f9ac5e) Thanks [@fforootd](https://github.com/fforootd)! - Improve fresh-app CLI recovery guidance and align agent automation hook docs with the rendered login controls.

## 0.1.0-alpha.9

## 0.1.0-alpha.8

## 0.1.0-alpha.7

## 0.1.0-alpha.6

### Patch Changes

- [#270](https://github.com/zitadel/nextgen/pull/270) [`30b4b41`](https://github.com/zitadel/nextgen/commit/30b4b411a9c99fc61d991f739636f93d7bee5b1d) Thanks [@vitorbari](https://github.com/vitorbari)! - Step `fields` and `actions` are now ordered `[{ name, ... }]` arrays on the wire (ADR 021). Templates iterate them in authorial order; the orchestrator builds `fields_by_name` / `actions_by_name` views for keyed lookups. The private `@zitadel/api-mock` workspace follows the same wire shape for tests. `gates` stays a name-keyed object for now.

## 0.1.0-alpha.5

### Patch Changes

- [#299](https://github.com/zitadel/nextgen/pull/299) [`f77ca44`](https://github.com/zitadel/nextgen/commit/f77ca44e85565976d26de0b6444b7fc5b1616e8c) Thanks [@fforootd](https://github.com/fforootd)! - Make the generated Next.js auth app easier for agents and developers to prove end-to-end registration, logout, and login in a visible browser.

- [#286](https://github.com/zitadel/nextgen/pull/286) [`3795b67`](https://github.com/zitadel/nextgen/commit/3795b6793c72b92300fc6a7d21c7562f0a25343e) Thanks [@bastionstack](https://github.com/bastionstack)! - Align the login flow with the latest Figma designs: load `branding.font_url` at document level so branded fonts (including the heading face) actually render, change the sign-in CTA from "Continue" to "Sign in", add the missing `identifier.field.password` label, drop the sign-up subheadline, and rename the passkey registration action to "Continue with a passkey". The default login flow no longer shows the post-registration passkey upsell screen — passkey registration is offered up front instead.

## 0.1.0-alpha.4

### Patch Changes

- [#279](https://github.com/zitadel/nextgen/pull/279) [`ce237ef`](https://github.com/zitadel/nextgen/commit/ce237ef355422c666769eef20df78bdc8ec0e0f9) Thanks [@fforootd](https://github.com/fforootd)! - Harden local setup guidance, Next 16 scaffolding, and login form automation.

## 0.1.0-alpha.3

## 0.1.0-alpha.2

### Minor Changes

- [#266](https://github.com/zitadel/nextgen/pull/266) [`01aed1e`](https://github.com/zitadel/nextgen/commit/01aed1e0de4ffd1ec6d78f8fa73f0ce19b907aa0) Thanks [@mridang](https://github.com/mridang)! - Allow configuring `<zitadel-login>` and `<zitadel-logout>` declaratively from HTML via `project-id`, `proxy-path`, and `url` attributes, so the components work on a plain page without JS or `configureZitadel()`. Configuration resolves in this order, highest first: the `project` property, then the `configureZitadel()` global, then the HTML attributes. The existing JS paths still win — the attributes are the no-JS fallback.

  Also fix the standalone bundle so it loads in a browser: it was built for Node and emitted an `import "node:module"` that browsers cannot resolve. It is now built for the browser, so `dist/standalone.mjs` is genuinely self-contained.

- [#261](https://github.com/zitadel/nextgen/pull/261) [`09aa2b1`](https://github.com/zitadel/nextgen/commit/09aa2b13da9dd0e15453f46f4d62fb2863835a0c) Thanks [@mridang](https://github.com/mridang)! - Add a standalone browser bundle (`dist/standalone.mjs`) so the components work on a plain HTML page via `<script type="module">` with no import map or bundler. Exposed via the `./standalone` export and `unpkg`/`jsdelivr`.

### Patch Changes

- [#231](https://github.com/zitadel/nextgen/pull/231) [`ce89c59`](https://github.com/zitadel/nextgen/commit/ce89c5941b4ae90849fac720ecc4a2a0c49c245d) Thanks [@bastionstack](https://github.com/bastionstack)! - Tidy the web components package: align README/AGENTS docs with the real SDK-config API, adopt idiomatic Lit patterns (`classMap`, `live()`, `ifDefined`, `@query`, a shared `emit()` helper), make post-step focus deterministic via `updateComplete` instead of `requestAnimationFrame`, centralise SDK/API resolution in a `resolveApi()` helper, correct the manifest registry (e.g. `zl-passkey` `method` attribute), and expand unit/browser test coverage.

- [#253](https://github.com/zitadel/nextgen/pull/253) [`c097a5f`](https://github.com/zitadel/nextgen/commit/c097a5f0b720e58920c692ec909960e9c44696e3) Thanks [@vitorbari](https://github.com/vitorbari)! - Add English labels for the `givenName`, `familyName`, and `dateOfBirth`
  fields the default register step now collects.

## 0.1.0-alpha.0

### Minor Changes

- [#45](https://github.com/zitadel/nextgen/pull/45) [`c82ed55`](https://github.com/zitadel/nextgen/commit/c82ed5564e949bf8fe73f449db9a2718b50e7edf) Thanks [@bastionstack](https://github.com/bastionstack)! - Add the first publishable surface of `@zitadel/components`:
  - The Lit-based atom substrate (`<zl-field>`, `<zl-submit>`, `<zl-action>`, `<zl-error>`) with manifests, parts, slots and the `zl-input` / `zl-submit` / `zl-action` CustomEvents that the orchestrator listens for.
  - A `--zl-*` token catalogue, base shadow-host styles and a focus-ring helper consumed by all atoms.
  - The `<zitadel-login>` orchestrator: open Shadow DOM, branding-to-tokens via `adoptedStyleSheets` (light/dark), pluggable `FlowTransport` (`FetchTransport`, `FixtureTransport`), DOMPurify allowlist for `zl-*`, font-url loader, branding shape validator, and a LiquidJS engine with banned `| raw`, the `| t` filter and the `{% mandatory_gates %}` patcher.
  - Bundled `default.liquid` + `auth_form.liquid` partials for centered and split layouts, plus an `en` locale stub.
  - Subpath exports for `./atoms`, `./manifests`, `./tokens`, `./orchestrator` and `./orchestrator/transport`.

- [#86](https://github.com/zitadel/nextgen/pull/86) [`0fa3fc9`](https://github.com/zitadel/nextgen/commit/0fa3fc9a5ec7f85f8d5ab771737e87decab8b404) Thanks [@bastionstack](https://github.com/bastionstack)! - Wire `<zitadel-login>` and `<zitadel-logout>` to the orval-generated
  `@zitadel/api` typed fetch client and consolidate flow mocking
  into the new workspace-internal `@zitadel/api-mock` package.

  The previous `FlowTransport` abstraction (and its `FetchTransport` /
  `FixtureTransport` / `WalkingFixtureTransport` / `ProxyTransport`
  implementations) is gone. So is the wire/internal type split — the
  orchestrator stores the orval `CreateFlow201` directly and the
  `adaptResponse` boundary is gone. Tests intercept at the network layer
  with MSW.

  Removed exports from `@zitadel/components` (and the
  `./orchestrator` subpath barrel):
  - `FetchTransport`, `FixtureTransport`, `WalkingFixtureTransport`,
    `ProxyTransport`
  - `FlowTransport`, `FlowTransportError`, `FixtureScript`,
    `FetchTransportOptions`, `ProxyTransportOptions`,
    `WalkingFixtureOptions`
  - `FlowDefinition`, `FlowDefinitionStep`, `FlowTransitionTarget`,
    `StartInput`
  - `FlowApiResponse`, `StartFlowInput`, `SubmitFlowInput`,
    `FlowStartInput`, `FlowSubmitInput`, `FlowResponse`, `FlowStep`,
    `FlowField`, `FlowAction`, `FlowGate`, `FlowSsoProvider`,
    `FlowFieldType`, `FlowPurpose`, `FlowStepComplete` — the wire shape
    comes from `@zitadel/api/generated/model` directly; consumers
    who need it should import from there.
  - The `@zitadel/components/orchestrator/transport` subpath
    export.

  Retained exports (now sourced from the dedicated `branding.ts` and
  `template-context.ts` modules):
  - `Branding`, `BrandingPalette`, `BrandingShape`, `BrandingTheme`,
    `BrandingTypography`, `BrandingAssets`, `FlowLayout`,
    `BrandingValidationResult`.
  - `FlowMessage`, `FlowIdentity`, `FlowError`, `LiquidContext` — the
    Liquid template context contract for tenant templates.

  Removed attributes/properties on `<zitadel-login>`:
  - `transport`, `base-url`, `proxy-base`. Configure the API base URL
    with `setApiBaseUrl()` from `@zitadel/api/runtime/base-url`,
    or use the new `api-base` attribute for declarative setups. A new
    `resume-flow-id` attribute resumes an existing flow handle.

  Removed attribute on `<zitadel-logout>`:
  - `proxy-base`. The element now calls the typed `endSession`
    operation (`GET /auth/end-session`) and forwards `client-id` /
    `post-sign-out-url` as query parameters.

  Behaviour changes:
  - `<zitadel-login>` emits a new `zitadel-flow-complete` CustomEvent on
    terminal steps with `{ behavior, redirect_uri?, handoff_token? }`.
    For `complete: "redirect"` it follows `redirect_uri`; for
    `complete: "show"` it falls back to the optional `post-sign-in-url`.
  - The submit body now matches the OpenAPI contract:
    `{ session_token, action, fields, gate_proofs?, sso_provider_id? }`
    posted to `/flow/{id}/submit`. The orchestrator re-reads the `id`
    from every response to track flow pivots and pops, and runs all
    calls with `credentials: "include"` so the stateless `_zflow`
    cookie round-trips.

  Mocking workflow:
  - The dev playground and unit tests both consume
    `@zitadel/api-mock` (`setupMock` for browser worker
    callers, `setupMockHandlers` for `msw/node`). The mock walks an
    `xstate` flow machine through identifier → password → done (with
    register and SSO branches) and exposes `applyBranding`,
    `getCapturedRequests`, and `resetFlow` helpers. The previous
    hand-rolled `dev/mock-flow-server.ts` is gone.

- [#73](https://github.com/zitadel/nextgen/pull/73) [`b118f74`](https://github.com/zitadel/nextgen/commit/b118f742cbd9e21cbb4616f36386f09f72a3cc69) Thanks [@bastionstack](https://github.com/bastionstack)! - Replace the `@nextgen/ui-lit` placeholder web components with the real
  `@zitadel/components` library across the demos and SDK packages.
  - Add `<zitadel-logout>`: an orchestrator-tier element built on the same
    design-token system as `<zitadel-login>`. It reads the `__nextgen_display`
    cookie, renders an avatar trigger + dropdown by default, and supports a
    `<template>`-slot mode with `{{name}}`, `{{email}}`, `{{initial}}`
    substitutions and `data-action="logout"` triggers. Fires `zitadel-signout`
    on completion.
  - Add `proxy-base` and `post-sign-in-url` attributes to `<zitadel-login>`.
    When `proxy-base` is set the orchestrator drives a new `ProxyTransport`
    against the SDK's `/__nextgen` proxy; `post-sign-in-url` navigates after a
    terminal step. `<zitadel-logout>` exposes `proxy-base` and
    `post-sign-out-url` for the symmetric flow.
  - Add `ProxyTransport`: a same-origin transport that speaks the
    `/v1/flow {action,email,password}` shape exposed by the
    `feat/sdk-packages` mock server / SDK proxy. Synthesises a single-step
    `FlowResponse` with `email` + `password` fields so the existing
    orchestrator + atom pipeline renders against it unchanged.
  - Drop the `@nextgen/ui-lit` package and switch `@zitadel/sdk-next`,
    `@zitadel/sdk-nuxt`, and the `apps/demo-next` / `apps/demo-nuxt` apps to
    re-export and consume `@zitadel/components` instead. Existing
    `<nextgen-login>` / `<nextgen-logout>` tags become `<zitadel-login>` /
    `<zitadel-logout>` with the same `proxy-base` and post-sign-{in,out}-url
    attributes.

- [#116](https://github.com/zitadel/nextgen/pull/116) [`c9b83b7`](https://github.com/zitadel/nextgen/commit/c9b83b7a2f17d196ddf7152079d73286d22d4eba) Thanks [@bastionstack](https://github.com/bastionstack)! - Introduce the design-token-driven foundation for the auth surface, replacing
  the demo styling baseline:
  - New `@zitadel/design-tokens` package — the single producer of the
    `--zl-*` CSS variable layer, the typed `tokens` / `cssVars` constants,
    and the Tailwind v4 `@theme` block. Backed by a version-pinned
    `figma-tokens.lock`, a Figma REST sync script, and a manual-trigger
    GitHub workflow that opens PRs with regenerated outputs. A snapshot
    test locks the public token surface.
  - New `@zitadel/ui-react` package — visually identical paired React components
    of every Lit atom (`<Button>`, `<TextField>`, `<Alert>`, `<Pill>`,
    `<Icon>`, `<Card>`, `<PageShell>`). Used by the internal Zitadel console
    and ships a single `styles.css` that consumes the design-token variables.
  - `@zitadel/components`:
    - Drop the legacy `<zl-submit>`, `<zl-action>`, `<zl-error>` atoms and
      the hand-rolled `src/tokens/` catalogue.
    - Add `<zl-button>` (full Figma matrix, form-associated), `<zl-alert>`,
      `<zl-pill>`, `<zl-icon>`, `<zl-card>`, `<zl-page-shell>`. Rebuild
      `<zl-field>` against the Figma Text Field spec.
    - Add `passkey-upsell` and `signed-in` Liquid templates and rewrite the
      default + auth-form templates to compose `<zl-page-shell>` →
      `<zl-card>` with the new atoms.
    - Rewrite `branding-to-tokens` to fan branding palette/density/radius
      onto the new `--zl-*` namespace and add `branding.attribution` for
      "Secured with Zitadel" footer control. Default theme switches from
      light to dark to match the published Figma variable mode.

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

### Patch Changes

- [#206](https://github.com/zitadel/nextgen/pull/206) [`3aa1d5f`](https://github.com/zitadel/nextgen/commit/3aa1d5f62af87fe4b6658dbed914bac515e3f0de) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Document the default fresh-app credential journey and refine the component copy
  and password autocomplete behavior for registration flows.

- [#223](https://github.com/zitadel/nextgen/pull/223) [`8a8d417`](https://github.com/zitadel/nextgen/commit/8a8d417923754d58c3967839ebc9ebf84154531b) Thanks [@peintnermax](https://github.com/peintnermax)! - exchange auth header and form-associated name property
