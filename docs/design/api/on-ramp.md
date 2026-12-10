# The on-ramp and customer authorization: contracts

> **Status:** Contracts for the lanes after the MVP, 2026-12-10.
> **Plan:** [After the MVP: the on-ramp](https://claude.ai/artifact/QPVpS13cRUyNxwS1duguWb).
> **Builds on:** [agent-authority.md](agent-authority.md) (the MVP contracts),
> [ADR 010](../../adrs/010-session-auth-attempt-check-model.md),
> [ADR 032](../../adrs/032-permission-catalogs.md),
> [ADR 034](../../adrs/034-external-permission-management.md),
> [ADR 038](../../adrs/038-user-credential-migration-and-recovery.md),
> [ADR 046](../../adrs/046-claim-lifecycle-v2.md),
> [ADR 097](../../adrs/097-authentication-requirements.md).

This page fixes the names, shapes and events that the on-ramp lanes and the
customer authorization lane share, so each can build without waiting for the
others. Internals (storage, packages, algorithms) belong to the lane that
builds them. Where this page and an older ADR disagree, this page wins for
these lanes, and the lane that touches the ADR adds an amendment.

The lanes build on the MVP branch `claude/project-thread-688sgh`, as the MVP
lanes did, and the review is at the end.

## The story the contracts serve

Shop from the MVP story now has users of its own before Zitadel arrives: a
users table and its own sign-in. With no person clicking except where a
person must:

1. A coding agent, with no Zitadel account, creates a project and adds an MCP
   server to Shop on `localhost`.
2. Claude connects to Shop's MCP server for one of Shop's existing users. The
   user is signed in to Shop already, so Shop vouches for them; Zitadel links
   the user by Shop's own id and never asks for a password.
3. The agent imports the rest of Shop's users with their password hashes;
   a user signs in to Shop through Zitadel with the old password, and one who
   forgot it resets it by email.
4. Shop says who may refund which store's orders as relations in its own
   model; the refund rule asks Zitadel whether the user may, and the decision
   records the answer.
5. The agent adds Shop's real origin. Zitadel asks the person to claim the
   project, the person signs in with a passkey, the agent sends the same call
   again, and Shop is live.

## Decisions taken

Florian chose to run the on-ramp and customer authorization side by side
(10 Dec 2026). The plan's other choices are taken as recommended there, and
this page builds on them:

| Choice | Taken |
| --- | --- |
| Unclaimed projects | Loopback origins only until claimed |
| Day 14, unclaimed | Stops, then deleted after a grace period |
| Events before claim | Visible to the project secret |
| Email | The customer's own provider key; managed sending later |
| Trust in vouching | Accepted; vouched sign-ins are marked in events and sessions |
| First way in | The app vouches; import follows in its own lane |

## 1. Unclaimed projects and claim

A project created without a credential is **unclaimed** until a person claims
it (ADR 046). A project created with a person's token is owned at once and
none of this section applies to it.

**What an unclaimed project can do.**

- **Origins: loopback only.** `createProject` without a credential takes only
  loopback origins (`localhost`, `*.localhost`, `127.0.0.1`, `[::1]`, any
  port); any other pattern, `primary` or `preview`, answers `400`
  `claim.origin_needs_claim` and creates nothing. `addProjectOrigin` with a
  non-loopback pattern on an unclaimed project answers `403`
  `claim.required` (below). Loopback origins are admitted without a pattern
  as today.
- **Email: dev inbox only**, whatever the login config says (section 4).
- **Events: visible to the project secret.** `listEvents`, `getEvent` and
  `aggregateEvents` answer a project secret of an unclaimed project with the
  project's events, as they answer a claimed project's admins. A person's
  token sees an unclaimed project's events only as a platform operator, as
  today.
- Everything else works as for a claimed project.

**`claim.required`.** An operation that needs a claimed project answers `403`:

```jsonc
{
  "code": "claim.required",
  "message": "A person must claim this project first.",
  "details": {
    "details": {                           // the ADR 030 producer slot, as auth.approval_required uses
      "claim_url": "https://<zitadel>/console/claim?project_id=proj_...&challenge_id=ch_...",
      "challenge_id": "ch_...",            // the existing challenge id prefix
      "expires_at": "2026-12-24T06:00:00Z" // the project's claim window end
    }
  }
}
```

The server opens (or reuses) a claim challenge for the project and returns its
link. The agent hands the link to the person, and after the claim sends the
same call again. In this round only `addProjectOrigin` with a non-loopback
pattern answers it; later paid capabilities will too.

**Claim challenges.**

- A challenge lives until the project's claim window ends (14 days from
  creation), not 10 minutes, and is used once. `createProjectClaim` reuses
  the open challenge of the project rather than opening a second one; there
  is at most one open challenge per project.
- The console's claim page shows the challenge's `expires_at`, which is now
  the same as the window.
- Completing a claim keeps the project secret. Nothing in the app changes.
- `completeProjectClaim` stays authenticated by a person's platform session
  only (ADR 046 §2): no project secret, PAT or agent token completes a claim.
- `createProject` keeps returning `preview_secret` in this round; the Claim
  lane does not touch it.
- Completing a claim emits `claim.completed` as today; the server also writes
  a `project.updated` with `owning_team_id`.
- Before the claim, the project's own secret reads its events; a platform
  user with a grant still reads none until the claim.

**After the window.** The claim window is 14 days from `created_at`. When it
ends unclaimed:

- The project is **stopped**: sign-ins, token requests, flows and OAuth
  admission refuse it for everyone. The management API answers the project
  secret `403` `claim.project_stopped` (details `window_ended_at` and
  `deletes_at`), except `getProject` and `getProjectClaimWindow`; platform
  operators and people are not refused there. `claim.required` likewise
  applies to project-secret callers.
- A job deletes a stopped project 7 days after the window ended, with
  `project.deleted` with payload `{ "reason": "claim_window_lapsed" }`
  (the `claims.lapse` job).
- `getProject` gains `claim`: `{ "status": "unclaimed" | "claimed" |
  "stopped", "window_ends_at": "...", "deletes_at": "..." }`, so an agent can
  warn the person early. `window_ends_at` and `deletes_at` are absent once
  claimed.

**The agent's path without an account.** The `zitadel` skill changes:

1. Signed in to Zitadel's MCP server: as today, the project is owned at once.
2. Not signed in: the agent calls `POST /projects` with no credential and
   loopback origins, writes `ZITADEL_PROJECT_SECRET` to the app's git-ignored
   env file, and connects the MCP server with the secret as bearer
   (`claude mcp add --transport http zitadel <url> --header "Authorization:
   Bearer ${ZITADEL_PROJECT_SECRET}"`, or the client's equivalent). The MCP
   server already takes a project secret.
3. It tells the person the project is unclaimed and when it stops, and that
   going live asks them to claim.

## 2. The app vouches for its users

An application whose users already sign in elsewhere can let its own server
confirm who is signed in, instead of asking the user to sign in again. Zitadel
links that user by the application's own id, or creates them.

`vouchFlow` is runtime surface called with a client's own secret, like the
token endpoint, so it is not one of section 4's own operations. Turning
vouching on is part of `applyLoginConfig`, as a client secret is.

**Turning it on.** The application's document in the login config gains:

```jsonc
"vouch": {
  "clients": ["web"],           // this application's confidential clients that may vouch
  "create": "auto"              // "auto": create an unknown user; "link_only": only existing links
  // "schema": optional, the id of a user schema (listSchemas); absent means
  // the flow's user schema. Pinned like a flow's user_schema when the config
  // is applied: a project schema the change does not carry is pinned at its
  // newest revision, and one the project does not have is refused with 400
  // release.unresolved_reference.
}
```

A vouch that still meets an unpinned schema answers 403 `vouch.not_allowed`
naming `vouch.schema`; it never answers 500.

Absent means the application cannot vouch. Only confidential clients may be
named.

**The vouch call.** The app's server calls it while a sign-in flow it serves
is open: the OAuth authorize already sends the browser to the app's own
sign-in page, where the SDK's widget runs the flow (agent-authority.md
section 2), so the SDK on the app's server sees the `flow_id` and the app's
own session in the same request.

`vouchFlow` `POST /flows/{flow_id}/vouch`, HTTP Basic authentication as a
client named in `vouch.clients`, carrying the browser's flow cookie
`_zflow_{flow_id}` as `submitFlowStep` does (`x-zitadel-cookie`). The flow's
state lives only in that sealed cookie, so the call is bound to the browser
whose flow it vouches. Runtime surface.

```jsonc
{
  "user": {
    "id": "u_8812",                 // the app's own user id; required, at most 255 bytes
    "email": "ana@example.com",     // optional
    "email_verified": true,         // optional; recorded as the user's verified email when it equals the user's email attribute
    "name": "Ana Lima"              // optional
  }
}
```

The server:

1. Refuses unless the cookie is present, unseals, names this `flow_id`, the
   flow is open, belongs to the client's project, and was started on an origin
   the project admits (`404` `flow.not_found` otherwise, so a flow id alone
   reveals nothing).
2. Finds the user linked to `app:<application slug>` with subject `user.id`.
   None found: with `create: "auto"` it creates a user from the given claims
   (email and name mapped to the schema's `email` and `name` attributes when
   the schema has them) and links it; with `link_only` it answers `404`
   `vouch.user_unknown`. An email that another user of the project already
   holds as a unique attribute answers `409` `vouch.email_taken` and creates
   nothing: vouching never merges accounts.
3. Records a `vouch` check on the flow's attempt and lets the flow finish as
   a signed-in user. The session's factor method is `vouch` (there is no
   `amr` claim today).

Other answers: `401` `vouch.client_unauthorized` for a wrong client secret
(no Basic header at all is the server's `401` `auth.unauthorized`); `403`
`vouch.not_allowed` for a client not in `vouch.clients` or a public one;
`403` `vouch.user_inactive` when the linked user is deactivated; `400`
`vouch.invalid` for a malformed `user.id`. A client unknown to the flow's
project is `404` `flow.not_found`, as above.

It answers `200` with the flow response `submitFlowStep` gives (the terminal
step with handoff and redirect, or the consent step for a third-party client
such as Claude), plus `vouch: { "user_id": "user_...", "created": true }`,
and sets the flow cookie.

**Links and tokens.** A vouched user has an identity link with source
`app:<application slug>` and the app's id as subject; `listUserIdentityLinks`
shows it with `source` instead of `connection_id`. An access token for an API of
that application, issued for a user who has such a link, carries
`app_sub`: the app's id for that user. The SDK's `caller` exposes it as
`appUserId` (`appUserId?: string`), so the MCP server finds its own user without a lookup.
`ZitadelCaller.userId` stays Zitadel's user id, which decisions and
`readDecision`'s match compare; `appUserId` is added beside it, optional, and
`verify()` and `decided()` keep their shapes (agent-authority.md section 8
gains the field).

**What a vouched session may do.** It signs in. It does not count as a
passkey or a second factor: an approval (agent-authority.md section 4) still
needs a fresh passkey or SSO step-up. A vouch stands for one credential:
a flow definition that asks for a second one lands on that step instead of
completing. Only sign-in and registration flows take a vouch; any other
flow (reauthentication, recovery) answers `404` `flow.not_found`.

**SDK.** The server SDKs that serve the sign-in proxy take a `vouch`
callback and the credentials of a client in `vouch.clients`
(`clientId`, `clientSecret`; defaults `ZITADEL_CLIENT_ID`,
`ZITADEL_CLIENT_SECRET`), used only for `vouchFlow`:

```ts
zitadel({
  clientId: process.env.ZITADEL_CLIENT_ID,
  clientSecret: process.env.ZITADEL_CLIENT_SECRET,
  vouch: async (request) => {
    const me = await getSessionUser(request);   // the app's own session
    return me ? { id: me.id, email: me.email, name: me.name } : null;
  },
});
```

The proxy vouches on the widget's `POST /flows`, for same-origin requests
only (the `Sec-Fetch-Site` rule of the handoff exchange): when the callback
returns a user, it calls `vouchFlow` with the new flow's cookie and hands the
browser the vouched answer. `null`, `404` `vouch.user_unknown` or `409`
`vouch.email_taken` hand back the original `createFlow` answer, so the person
signs in as usual; so do `403` `vouch.user_inactive` and any other failure.
The callback gets a copy of the browser's request without its body and
returns `{ id, email?, emailVerified?, name? }` or `null`. All six server
SDKs take it, through sdk-core. The Nuxt module cannot carry a function in
runtime config, so a Nuxt app answers the `zitadel:vouch` Nitro hook
(`answer.user = ...`) and sets the client with `NUXT_ZITADEL_CLIENT_ID` and
`NUXT_ZITADEL_CLIENT_SECRET`; `createZitadelMiddleware` built by hand still
takes the option.

**Events.** `auth.check.succeeded` with `check_type: "Vouch"` and the
vouching `client_id`, as the other check types are recorded; `user.created` with `source: "vouch"` when one was created;
`idp.identity_link.created` with `source: "app:<slug>"`.

## 3. Import users

`importUsers` `POST /users/import`, a project secret or an admin's token with
`user.write`. Management surface.

```jsonc
{
  "source": "shop",                       // an application slug: links are app:<source>
  "users": [                              // 1 to 500
    {
      "id": "u_8812",                     // the source's id; the import is idempotent by it
      // "schema": optional, a schema id from listSchemas; absent means the login config's user schema
      "attributes": { "email": "ana@example.com", "name": "Ana Lima" },
      "email_verified": true,
      "password": { "encoded_hash": "$2a$10$..." },   // optional
      "identity_links": [ { "idp_id": "idp_...", "subject": "1093..." } ]  // optional
    }
  ]
}
```

- One user is one transaction. The answer lists every user with `status`
  `created`, `updated`, `unchanged` or `failed` and, when failed, the error
  `code` and `message` as flat fields of that entry. The call answers `200`
  even when some failed.
- `source` must be the slug of an application of the project; otherwise the
  whole call answers `400` `user.invalid`.
- A user already linked to `app:<source>` with that id is updated: its
  attributes are replaced, its password is set only if it has none.
- `encoded_hash` takes every format the server verifies (argon2, bcrypt,
  scrypt, pbkdf2, sha2, the md5 forms, phpass, drupal7) plus Firebase's
  scrypt, which the Import lane adds. An unknown format fails that user with
  `user.password_hash_unsupported`; a hash that cannot be read, or whose cost
  is above the deployment's maximum, with `user.password_hash_invalid`. A
  cost below the deployment's minimum (bcrypt below 10, for example) is
  accepted: the source already held that hash, and the password moves to the
  project's method on the user's next sign-in (ADR 038).
- `email_verified: true` records the user's email attribute, and only that,
  as the verified address, for created and re-imported users; a changed
  verified address on re-import answers `updated`. Without it nothing is
  recorded, and an address the user proved since is kept.
- Hashes skip the password policy, as the bootstrap import does; the policy
  applies when the user next sets one.
- `identity_links` must name an `idp_id` of the project; the link lets the
  user sign in through that provider at once.
- Events: per user as `createUser` and `setUserPassword` emit, with
  `source: "import"`, never the hash.
- It creates sign-ins, so it is one of Zitadel's own let-in operations
  (agent-authority.md section 4): called with an agent's OAuth token it
  answers `403` `auth.approval_required` and goes through once a person
  approves. It is in `approvedOperations` in `internal/api/own_operation.go`.

The `zitadel-bring-users` skill holds a recipe per source: where the export
is, which hash format it uses, and what to do without hashes (vouch, then a
reset by email). Known today: Clerk's dashboard CSV carries password digests,
its API and CLI exports do not; Auth0 gives hashes only through a support
case; Cognito gives none, so Cognito apps vouch.

## 4. Email delivery

**Configuration.** The login config gains `email`:

```jsonc
"email": {
  "provider": "resend",                       // "resend" | "smtp"
  "from": "Shop <no-reply@shop.example>",
  "api_key": "${{ RESEND_API_KEY }}",         // resend: a secret variable
  "smtp": {                                   // smtp only
    "host": "smtp.example.com", "port": 587,
    "username": "${{ SMTP_USER }}", "password": "${{ SMTP_PASSWORD }}"
  }
}
```

Writing `email` needs the scope `email.write`. Secrets are secret
variables, read live as for client secrets. Outbound
connections follow the egress policy of
[ADR 061](../../adrs/061-egress-policy-user-injectable-urls.md).

**Dev inbox.** An unclaimed project, and a claimed one without `email`, sends
nothing: every message lands in the project's dev inbox. `listDevMessages`
`GET /dev_inbox/messages` (project secret or an admin's token with
`dev_inbox.read`; admin only, since messages hold sign-in codes) lists them,
newest first, kept 24 hours. The MCP tool of the same name lets an agent read a code
while it tests a flow.

**What sends mail in this round.**

- **Email verification:** a flow action `email_code` (6 digits, 10 minutes,
  5 tries, resend after 30 seconds) mails the code as the flow enters the
  step, answers a step `challenge` with `method: "email_code"`, takes
  `{"code": "..."}` as proof, and marks the user's email verified. A sign-up
  flow asks for it in a step after `create_user`. A flow action `totp` checks
  an authenticator app code the same way.
- **Password reset:** a `recovery` flow mails the code only to a verified
  address; an unknown or unverified address sees the same step and nothing is
  mailed. A user with TOTP is routed by the implicit outcome `totp_required`
  (ADR 097). The `on_success` `set_password` sets the new password once the
  checks passed and signs the user in; a user who has passkeys and no
  password is refused with `error.recovery_required`. The step that sends the
  code answers after a fixed 1.5 seconds for real and unknown addresses alike
  and mails in the background; a provider failure is recorded as
  `email.failed`, never a step error. On a serverless host a mail still
  sending after the answer may wait for the instance's next request.
  Step errors: `error.code_invalid`,
  `error.code_expired`, `error.totp_required`, `error.recovery_required`.
  Auth checks `EmailCode` and `TOTP`; attempts store only hashes.
- **Default login:** a new project's default flow verifies the email after
  register-password (step `verify`, `email_code`) and serves the `recovery`
  purpose (steps `forgot`, `totp` when `totp_required`, `new_password` with
  `set_password`); the password step offers `recover`. A project with no
  provider, or not yet claimed, gets its codes in the dev inbox, so sign-up
  works locally without mail. Existing projects keep their flows, and the
  platform project keeps its own sign-up flow.
- **Invitations:** `createInvitation` takes an optional invitee `email` and
  sends the link to it, and still returns the link. The answer gains
  `email_delivery`: `sent`, `dev_inbox` or `failed`. A failed mail still
  creates the invitation.

**Verified email.** A user's verified address is kept in its own store
(`user_verified_emails`); `email_code` writes it, and so does a vouch or an
import whose `email_verified` is true, for the address that is the user's
email attribute only. An address the user does not hold is never recorded.

Events: `email_settings.created` when a login config sets how the project
sends mail (provider and variable references, never a secret), and
`email.sent` and `email.failed` (provider, template, recipient's user id;
never the code or the address).

## 5. Customer authorization models

A project defines its own types and relations, writes relations about its own
objects, and asks Zitadel whether a user may do something. It shares the
OpenFGA parser and the profile validator with Zitadel's own access (ADR 032)
and the app-group catalog (ADR 034); relations live in their own
`relation_tuples` table and a small checker of their own answers them,
because the system resolver's tables take fixed principal kinds. It answers
ADR 034's open questions for this round below.

**The model.** The login config gains `authorization`:

```jsonc
"authorization": {
  "model": "model\n  schema 1.1\ntype user\ntype team\n  relations\n    define member: [user]\ntype store\n  relations\n    define manager: [user, team#member]\n    define refunder: [user] or manager\ntype order\n  relations\n    define store: [store]\n    define can_refund: refunder from store\n"
}
```

- OpenFGA DSL 1.1, parsed by the upstream parser (ADR 032 §2). The profile in
  this round: direct relations, computed usersets, union, tuple-to-userset up
  to 4 hops, and `team#member` usersets. Intersection, exclusion,
  conditions, wildcards and contextual tuples are refused when the config is
  applied, with the position of the construct.
- `user`, `team` and `client` are Zitadel's own types and refer to the
  project's users, teams and clients; every other type is the customer's,
  with opaque ids (`[A-Za-z0-9_.:-]{1,255}`).
- Applying a model that removes a type or relation still used by stored
  relations answers `409` with the counts. Undo restores the previous model
  without that check; a stored relation the model no longer allows is
  ignored by checks (it never allows).
- `getAuthorizationModel` `GET /authorization_model` reads the live model.
- Scopes: `authorization.read` (read the model, `queryRelations`, viewer
  role) and `authorization.write` (`writeRelations`, editor role; also needed
  by `applyLoginConfig` when the config carries `authorization`).

**Relations.** Management surface for writes, runtime surface for checks.

- `writeRelations` `POST /relations`: `{ "writes": [...], "deletes": [...] }`,
  each `{ "object": "store:s1", "relation": "manager", "subject":
  "user:user_..." | "team:team_...#member" | "client:client_..." }`, at most
  100 in all, one transaction. A relation the model does not allow answers
  `400` with the index. Writing an existing relation or deleting a missing one
  succeeds unchanged.
- `queryRelations` `POST /relations/query`: filter by `object`, `relation`,
  `subject` (any combination), paged.
- `checkRelation` `POST /relations/check`: `{ "subject": "user:user_...",
  "relation": "can_refund", "object": "order:ord_42" }` answers `{
  "allowed": true }`. Called by the app's server with HTTP Basic as a client
  of the project; with `subject` the body also names `project_id`, since a
  client id alone does not name the project. Instead of `subject` it may send
  `token`: the user is the token's `sub`, and the project is the token
  issuer's. For a token where someone acts for the user (`act`), the
  answer is the user's relation, and the token must hold a scope of an API of
  the calling client's application; the decision call (below) is where
  delegation and limits are judged.
- A client may hold relations (`client:` subjects), so an agent acting as
  itself can be allowed on its own (ADR 034 question 1).
- Permissions are checked at use, not copied into tokens, in this round
  (ADR 034 question 2): no permission claims in access tokens.

**In decisions.** This builds on section 3's one decision call; there is no
second decision path. `checkRelation` answers a question and records
nothing; a check that should be on record goes through a decision. An action's `when` (agent-authority.md section 3) gains
`allowed(relation, object)`: true when the caller's user holds `relation` on
`object` in the project's model. `object` is usually built from `resource` or
`context`, for example `allowed("can_refund", "order:" + context.order_id)`.
The subject is `user:<id>`, or `client:<id>` when no user is acted for;
each question is asked once per decision, at most 8 per decision. A
decision that used it records them in its event as `relations: [{ relation,
object, subject, allowed }]`. `allowed()` never turns an error into
`false`: a missing model, a question the model does not fit, a malformed
object or more than 8 checks answer `400` `dec.invalid` with the reason in
details. A rule reads the call's `resource` through the variable of that
name; reading it when the call sent none is also `dec.invalid`.

**Events.** `authz.relation.written` and `authz.relation.deleted` (object,
relation, subject); `authz.model.updated` with the login config version.
Checks are not events, because an app may make many; decisions that use them
are.

## 6. Lanes

Each lane branches from the MVP branch and opens pull requests into it. The
review is at the end.

| Lane | Builds | Owns | Needs first |
| --- | --- | --- | --- |
| Claim | Section 1: loopback-only origins, `claim.required`, challenge lifetime and reuse, events for the project secret, stop and delete job, `getProject.claim`, console expiry, the skill's path without an account | `endpoints/projects` claim parts, `internal/service/claim.go`, the console claim page, `skills/zitadel` and the MCP `zitadel-project` skill | nothing |
| Vouch | Section 2: `vouch` in the application document, `vouchFlow`, `app:` links, `app_sub` in tokens, the SDK option in the server SDKs and `caller.appUserId` | `endpoints/flows` vouch, flow engine check, `internal/oauth` claim, `packages/sdk-*` proxy option, `packages/sdk-resource` caller | nothing |
| Import | Section 3: `importUsers`, Firebase scrypt verifier, the `zitadel-bring-users` skill | `endpoints/users/import`, `internal/crypto` verifiers, the skill | Vouch's `app:` link shape (this page) |
| Email | Section 4: `email` config, Resend and SMTP senders, dev inbox, `email_code`, reset, invitation mail | `internal/email` (new), flow engine email steps, `endpoints/dev_inbox` | Claim for the unclaimed rule (this page is enough to start) |
| Authorization | Section 5: `authorization.model`, relations endpoints, `allowed()` in decisions | `internal/authz` app-group catalog, `endpoints/relations`, decision rules in `internal/policy` | nothing |
| Shop and harness | Shop with its own users table and sign-in, vouching; import of its seed users; store managers as relations; the five steps of the story run by a real agent | `apps/demo-shop`, `apps/agent-e2e` | everything, against this page from day one |

Generated code is never merged by hand: a lane regenerates it after each
merge of the MVP branch. Each lane adds a guide, a skill change and a
diagram, as the MVP lanes did. Migration numbers: take the branch's highest
plus one at merge time, never a lower gap (pg 000080 / sqlite 000067 at
fe6638307). An operation that lets someone in or locks them out joins
`approvedOperations` in `internal/api/own_operation.go` and
`api/cmd/gen_openapi_errors` (a test keeps them in step); tell the MVP
integrator so agent-authority.md section 4 lists it. Branch from the MVP
branch at fe6638307 or later.

## Not in this round

Managed email sending, SMS, magic links as a primary sign-in, lazy migration
that checks a password against the old system, permission claims in tokens,
listing objects a user may act on, intersection and exclusion in models,
SCIM inbound, passkey import.
