# Agents acting through Zitadel: the MVP contracts

> **Status:** Contracts for the MVP lanes, 2026-12-09.
> **Plan:** [Nextgen MVP: cut, keep, build](https://claude.ai/artifact/ET1hzo3kbN2Tn1M7Hsp14Z).
> **Builds on:** [ADR 082](../../adrs/082-oauth-and-oidc-server.md) §5, §7, §8,
> §10, §11, [ADR 033](../../adrs/033-internal-permission-management.md) §3,
> §5, [ADR 048](../../adrs/048-wide-events-internal-audit-primitive.md),
> [ADR 066](../../adrs/066-operation-policies.md),
> [ADR 097](../../adrs/097-authentication-requirements.md).

This page fixes the names, shapes, ids and events that the MVP lanes share,
so that each lane can build its part without waiting for the others. It does
not fix internals: storage, packages and algorithms belong to the lane that
builds them. Where this page and an older ADR disagree on something the MVP
needs, this page wins for the MVP, and the lane that touches the ADR adds an
amendment.

## The story the contracts serve

A sample product, Shop, has a web app, an MCP server and a support agent that
refunds orders. The MVP works when, with no person clicking:

1. A coding agent adds an MCP server with sign-in and consent to Shop.
2. It connects one of Shop's business customers' Okta to that customer's
   team.
3. Shop's support agent refunds an order for a user. Zitadel issues the
   agent's authority and decides each refund: up to $500 yes, up to $5,000
   only after a person approves, above that no. Shop reports how each
   refund ended.
4. An operations agent finds a delegation that looks wrong, traces who
   allowed it, and revokes it.
5. The person on call reads what happened and undoes a change in one step.

## 1. Protected APIs and MCP servers

An application's document gains `apis`: the APIs and MCP servers it serves
([ADR 082 §5](../../adrs/082-oauth-and-oidc-server.md#5-protected-apis-and-scopes),
§10). They are applied like every other part of the login config
(`applyLoginConfig`), so they are live at once and undone with
`undoLoginConfig`.

```jsonc
{
  "slug": "shop",
  "name": "Shop",
  "clients": [
    { "slug": "web", "type": "confidential", "secret": "${{ SHOP_WEB_SECRET }}", "grant_types": ["authorization_code", "refresh_token"], "redirect_uris": ["https://shop.example/callback"] },
    { "slug": "support-agent", "type": "confidential", "secret": "${{ SHOP_AGENT_SECRET }}", "grant_types": ["client_credentials", "urn:ietf:params:oauth:grant-type:token-exchange"] },
    { "slug": "mcp", "type": "confidential", "secret": "${{ SHOP_MCP_SECRET }}", "grant_types": ["client_credentials"] }
  ],
  "apis": [
    {
      "slug": "support",
      "identifier": "https://shop.example/mcp",   // the resource indicator (RFC 8707) and the token's aud
      "kind": "mcp",                               // "mcp" or "http"
      "name": "Shop support",                      // shown on the consent screen
      "third_party": true,                         // third-party clients (Claude, Codex, ...) may ask for it
      "access_token_lifetime": "5m",               // at most 1h
      "clients": ["mcp"],                          // this application's clients that may verify its tokens and ask for decisions
      "scopes": [
        { "name": "orders.read", "description": "See your orders" },
        { "name": "refunds.write", "description": "Refund your orders" }
      ],
      "actions": [ /* section 3 */ ]
    }
  ]
}
```

A confidential client's `secret` names a project variable, never the value.
The server generates no client secrets in the MVP: the agent generates one
(32 random bytes, base64url), stores it as a secret with `setVariables`
before `applyLoginConfig` (`PUT /login_config`, the only write of the
config), and writes the same value to the product's environment. A secret
variable is read when a request uses it, not frozen with the config
version: `setVariables` rotates it at once, and `undoLoginConfig` never
brings back a secret that was replaced. Plain variables stay frozen with
the version. Because the live config reads the secret on every use,
`deleteVariable`, or a `setVariables` that removes it, empties it or makes
it plain, is refused with 409 while the live login config names it; the
answer lists the clients that name it. Apply a config without the reference
first, then remove the secret.

Rules the server enforces:

- `identifier` is an absolute `https` URL (or `http://localhost`), unique in
  the project. `slug` is unique in the application.
- A token request with `resource` in a customer project must name a declared
  `identifier`; anything else answers `invalid_target`. Today the server
  passes `resource` through unchecked; that ends.
- A scope a client asks for with `resource` must be one of that API's
  `scopes`; anything else answers `invalid_scope`. A third-party client may
  ask only for an API with `third_party: true`. The consent screen shows each
  scope's `description`.
- A client may ask for an API when the API has `third_party: true` or the
  client is a first-party client of the application that declares it. A
  first-party client of another application in the project needs
  `third_party: true` in the MVP.
- Only the login config declares `apis`; an application registered on its
  own (`POST /applications`) cannot, so `identifier` uniqueness is checked
  when the config is applied.
- An access token for an API carries `iss`, `sub`, `aud` (the
  `identifier`), `exp`, `iat`, `jti`, `client_id`, `scope`, `sid` (the
  user's session), `grant_id` when a refresh grant exists, `delegation_id`
  when it was issued under a delegation, and `act` when someone acts for the
  user (section 2). Its JOSE `typ` is `at+jwt`. Every access token issued
  for a user's session carries `sid`, also one without `resource`.

## 2. Agent identities and delegation

**Client credentials.** A confidential client with the `client_credentials`
grant type gets a token for one API (`resource` required) with
`sub = client_id`, no `act`, and the API's scopes it asks for. It is the
agent acting as itself. Its `iss` is the issuer the request derives when it
came through an admitted origin; otherwise, when a backend calls the server
directly, it is the project's back-channel issuer
`<public base>/oauth/<project_id>`, the base the `jwks_uri` of every one of
the project's issuers sits under. That issuer serves no metadata of its own.

**Endpoints.** A customer project's issuer on an admitted origin names
every endpoint a client calls under the issuer itself, served through the
app proxy: `authorization_endpoint`, `token_endpoint`,
`revocation_endpoint`, `userinfo_endpoint` and `end_session_endpoint` are
all `<issuer>/<path>`. Clients such as Claude refuse a token endpoint on
another domain than the issuer (`token_endpoint_cross_domain`), and a
token request that goes through the issuer's origin derives that issuer,
which an ID-JAG's `aud` must then equal. Only `jwks_uri` stays on the back
channel, `<public base>/oauth/<project_id>/jwks`: no client calls it during
a grant, and verifiers read the back-channel issuer off it (section 8). The
server keeps answering the same paths on the back channel for backends that
call it directly, and a token issued there carries the back-channel issuer.
The platform project's issuer is on the server's own origin, so nothing
changes for it.

**Token exchange** (RFC 8693) at the token endpoint, for a confidential
client with the grant type
`urn:ietf:params:oauth:grant-type:token-exchange`:

| Parameter | Value |
| --- | --- |
| `subject_token` | An access token this project issued for a user, carrying `sid`; one without it answers `invalid_grant`. Its session (and refresh grant, if any) must still stand. |
| `subject_token_type` | `urn:ietf:params:oauth:token-type:access_token` |
| `resource` | One declared API `identifier`. Required. |
| `scope` | Optional. Never more than the subject token's scopes that the API defines. |
| `actor_token` | Not used in the MVP: the authenticated client is the actor. |

The MVP allows the exchange only when the subject token's client belongs to
the same application as the requesting client (Shop's web app hands the
signed-in user to Shop's support agent). So the web app signs its users in
with the authorization code flow (client `web`, PKCE; the issuer sends the
browser to the app's own sign-in page, where the SDK's widget still runs) and
keeps their access token on its server. A session token of the SDK's sign-in widget is not a
subject token in the MVP. Across applications needs consent
and comes later. The issued token has `iss` copied from the subject token, `sub` = the user, `client_id` = the
requesting client, `act = { "sub": "<requesting client_id>" }`, nested
under the subject token's own `act` when it had one, and a `delegation_id`.
Its lifetime ends no later than the subject token's session.

**Delegation.** A delegation is a consent, a token exchange, or an
operator's act-as ([ADR 082 §7](../../adrs/082-oauth-and-oidc-server.md#7-tokens)).
Each has one id, `dlg_<ulid>`, shared by its record, every token issued
under it and every event. The record holds: `type` (`consent`, `exchange`, `id_jag`),
`user_id`, `client_id` (who acts), `grantor` (the user who consented, or for
an exchange the user of the subject token), `parent_id` (the delegation of
the subject token, if any), `resource`, `scopes`, `created_at`,
`expires_at`, `revoked_at`. Existing consents get a delegation id.

Management operations (MCP tools and HTTP, project admin):

- `listDelegations` `POST /delegations/query`: filter by `user_id`,
  `client_id`, `resource`, `type`, `active`.
- `getDelegation` `GET /delegations/{delegation_id}`.
- `revokeDelegation` `POST /delegations/{delegation_id}/revoke`: ends the
  delegation, every delegation whose `parent_id` chain leads to it, and every
  token and refresh grant issued under them. Destructive.

Records also carry `revoked_reason`, `session_id` and a computed `active`;
an `id_jag` record also carries `issuer`, and `idp_id` when it came
through a team connection.
The operations need `delegation.read` and `delegation.delete`, and form the
MCP tool set `delegations`.

**ID-JAG** (identity assertion authorization grant, the MCP
enterprise-managed authorization; Claude calls it Enterprise Managed Auth)
comes after token exchange in the same lane: a
`urn:ietf:params:oauth:grant-type:jwt-bearer` request whose `assertion` is
an ID-JAG. It reuses the assertion checks of draft PR 3657.

- Trusted issuers: the `issuer` of an enabled team connection, and the
  enabled trusted issuer of a team, such as a Claude organization's
  `https://identity.anthropic.com/issuers/<id>` (both section 10). Nothing
  else is trusted. An issuer is trusted at most once in a project. Turning
  either off stops new grants at once and revokes the active `id_jag`
  delegations from that issuer (`revoked_reason` `issuer_disabled`).
- Keys: from `<iss>/.well-known/openid-configuration`, whose `issuer` must
  equal `iss` exactly; read only `issuer` and `jwks_uri` (a Claude issuer's
  document holds nothing else). Never take a key or key URL from the JWT
  header. `alg` is ES256 or RS256.
- The assertion: JOSE `typ` `oauth-id-jag+jwt`; `aud` the issuer the
  request derives, byte for byte, as a string or a one-element array (the
  back-channel issuer serves no metadata, so no client can learn it as an
  `aud`); `client_id` equal to the requesting client; `iat` not in the
  future, `nbf` passed, `exp` not passed and at most 5 minutes after `iat`,
  with at most 60 seconds of clock skew; `jti` present and used once per
  issuer, kept until `exp` plus 60 seconds and claimed atomically. The
  draft lets a client present the same assertion again until `exp`; we do
  not, because a public client makes the assertion a bearer credential, so
  a client that lost an answer asks its issuer for a new one.
- The client may be public, a client ID metadata document with
  `token_endpoint_auth_method` `none`, as Claude is: the signed
  assertion binds it. It may ask only for an API with `third_party: true`.
- `resource`: from the request, else from the assertion's `resource`
  claim; when both are there they must be equal. Exactly one declared
  `identifier`, as everywhere. With neither, the one API the client may
  ask for, when there is exactly one.
- The user, from a team connection: the assertion's `sub` resolved through
  the identity link to that connection; when there is none, created as
  section 10 creates one (owned by the team, email in its `domains`, never
  linked to an existing account by email).
- The user, from a trusted issuer: its `sub` is opaque and differs per
  issuer, so the user is the one active user with an active membership in
  that team whose `email` attribute equals the assertion's `email` (whole
  address, case ignored) and is held as a unique claim (`x-unique` team or
  project), so no second account can hold it. The server stores no
  verified-email state; membership is the team's vouching. Never created
  (team domains are not proven). When the assertion has `aud_tenant`, it
  must equal that team's `team_id`.
- Errors: a bad `resource` parameter answers `invalid_target`; a failed
  check of the assertion, including a `resource` claim this project does
  not declare, answers `invalid_grant`; a client document that is refused
  or cannot be fetched answers `invalid_client`; a valid assertion for
  whom no user resolves answers `access_denied` (ID-JAG section 4.4.3).
- No consent screen (the company decided) and no refresh token (the
  client asks for a new assertion). The response carries `expires_in`. The
  token carries no `sid`, so it cannot be the subject of a token exchange.
  It is issued under a new delegation of `type` `id_jag` with `grantor` the
  user, the assertion's `issuer`, and the connection's `idp_id` when it
  came through one.
- Metadata advertises the grant type in `grant_types_supported`,
  `authorization_grant_profiles_supported` with
  `urn:ietf:params:oauth:grant-profile:id-jag`,
  `client_id_metadata_document_supported`, and `none` among the token
  endpoint's auth methods.
- The `id_jag` delegation records the login config version that was live
  when it was issued, as every delegation does (section 7), so undoing the
  version that declared its API or client ends it.

**ID-JAG on the platform issuer** (Florian, 10 Dec 2026) lets a company's
Claude organization reach Zitadel's own MCP server for its people, so Claude
manages Zitadel itself through Enterprise Managed Auth. It follows the rules
above, with these differences:

- Trusted issuers: the enabled trusted issuer of a team in the platform
  project (`setTeamTrustedIssuer` on that team, the same let-in operation).
  No team connection of the platform is trusted.
- `aud`: the platform issuer, which the request derives on the server's own
  origin. `resource`: Zitadel's own MCP endpoint, the identifier its
  protected-resource metadata names; nothing else. Any client ID metadata
  document client may ask for it, as in the code flow.
- The user: the one active platform user with an active membership in that
  team whose `email` equals the assertion's, as above. Never created.
- Zitadel's own API takes the token without a `sid` while its `id_jag`
  delegation is live and the user active, checked on every call. Its
  scopes are those the request or assertion asks for (the MCP server's
  default when neither does), a ceiling over the person's own grants by the
  rule personal access tokens follow
  ([ADR 095](../../adrs/095-personal-access-tokens.md)), so the token never
  holds more than the person.
- Every operation that lets someone in or locks someone out still answers
  with a decision (section 4), approved on the approval page with a fresh
  passkey or company sign-in on the platform issuer. An assertion alone
  makes no admin, no personal access token and no project secret: those
  calls ask a person (section 4), and `applyLoginConfig` and
  `undoLoginConfig` on the platform project are refused to such a token
  with `403` `auth.approval_required`.
- It lands after the Shop's run with Claude passes, as one pull request of
  the Delegation lane.

## 3. Decisions at use

An API declares the actions it wants decided, with their rules, in its
`actions`:

```jsonc
"actions": [
  {
    "name": "refund.create",                  // [a-z][a-z0-9_.-]*, unique in the API
    "description": "Refund an order",
    "scope": "refunds.write",                 // the caller's token must hold it
    "context": {                              // what the API passes with each call, typed
      "amount": "number",
      "currency": "string",
      "order_id": "string"
    },
    "rules": [                                // first match wins; no match answers deny
      { "name": "small",  "when": "context.amount <= 500",  "decide": "allow" },
      { "name": "medium", "when": "context.amount <= 5000", "decide": "ask", "approvals": 1 },
      { "name": "large",  "decide": "deny" }
    ]
  }
]
```

- `when` is CEL over `context`, `caller` (`user_id`, `client_id`,
  `delegated`, `scopes`), `action` and `resource` (the call's), compiled
  with the limits of the policy engine
  ([`internal/policy`](../../apps/api/internal/policy)). A rule without
  `when` always matches. A call that leaves out a context key or the
  `resource` a rule reads is refused with `400 dec.invalid` and records
  nothing.
- `allowed(relation, object)` in `when` asks the project's authorization
  model ([on-ramp.md](on-ramp.md) §5) whether the caller holds `relation`
  on `object` (`type:id`), for example
  `allowed("can_refund", "order:" + context.order_id)` or
  `allowed("can_refund", resource)`. The subject is `user:<id>` for the
  user acted for, or `client:<id>` when no user is. It reads the model that
  is live when the call comes. It never answers `false` in place of an
  error: no model in the login config, a question the model does not fit, a
  malformed object, or more than 8 distinct checks in one decision refuse
  the call with `400 dec.invalid` (with a `reason` in its details), and a
  storage failure is a server error. Each distinct question is asked once
  per decision and recorded in the decision event's `relations` (section 5).
- `decide` is `allow`, `deny` or `ask`. `ask` needs `approvals` people
  (default 1) who hold the `approver` relation on the API (below).
- Context types are `string`, `number`, `boolean`. A call that sends an
  undeclared key or a wrong type is refused with `400`.

**Who may act for whom, and who may approve,** are relations, checked by the
FGA resolver ([ADR 033](../../adrs/033-internal-permission-management.md)):

- A caller acts for a user only through a live delegation (section 2). A
  revoked or expired delegation answers `deny` with reason `delegation`.
- The system catalog gains the object type `api` with the relation
  `approver: [user, team#member]`. It is written and revoked as a grant
  (`createGrant`, `deleteGrant`), so who may approve is itself recorded
  authority. `createGrant` takes relation `approver` with an `api` field
  holding the API's `identifier`; the object is that API in the project,
  and the user or team is one of the project's own (not the platform's).
  `queryGrants` and `deleteGrant` work on these rows unchanged. Only a
  project admin writes them. Creating one gives authority, so it is one of
  Zitadel's own operations of section 4; deleting one answers at once.

**The decision call.** The API's backend calls it with HTTP Basic
authentication as one of the API's `clients` (as for introspection). It is
runtime surface (`x-zitadel-surface: runtime`).

`requestDecision` `POST /decisions`

```jsonc
{
  "token": "<the access token the API received>",
  "api": "https://shop.example/mcp",          // must equal the token's aud
  "action": "refund.create",
  "context": { "amount": 600, "currency": "USD", "order_id": "ord_42" },
  "resource": "order:ord_42"                  // optional; recorded, and `resource` in rules
}
```

The server verifies the token itself, so the caller chain in the decision is
Zitadel's, not what the API claims. It accepts any issuer of the API's
project: the back-channel issuer or one on an admitted origin. Answer `200`:

```jsonc
{
  "decision_id": "dec_01KX...",
  "decision": "ask",                          // "allow" | "deny" | "ask"
  "rule": "medium",                           // the rule that matched; absent when none did
  "reason": "rule",                           // "rule" | "scope" | "delegation" | "no_rule"
  "expires_at": "2026-12-09T23:05:00Z",
  "caller": { "user_id": "user_...", "client_id": "client_...", "act": { "sub": "client_..." }, "delegation_id": "dlg_..." },
  "approval": { "approval_id": "apv_01KX...", "url": "https://<zitadel>/console/approvals/apv_01KX...", "required": 1, "given": 0 }
}
```

- `allow`: the API may run the action once, before `expires_at` (5 minutes),
  and then reports the outcome.
- `deny`: final. No outcome is expected.
- `ask`: an approval is pending until `expires_at` (24 hours). When it is
  granted, the decision becomes `allow` with a new `expires_at` of 5
  minutes. The API reads it with `getDecision`.

`getDecision` `GET /decisions/{decision_id}`: the same body, with `status`
`pending`, `allowed`, `denied`, `declined`, `expired`, `succeeded`,
`failed` or `unknown`.

`reportOutcome` `POST /decisions/{decision_id}/outcome`

```jsonc
{ "outcome": "succeeded", "detail": { "refund_id": "re_9" } }   // "succeeded" | "failed"; detail: at most 2 KiB
```

It is accepted once, only for an `allowed` decision, and answers `409`
otherwise. A decision that is allowed and has no outcome when it expires is
marked `unknown` by a job, and that is an event like any other: a gap shows
up, it is not silence.

Every decision records the application revision whose rules decided it, so
"which rule allowed this, and what did it say then" has one answer.

**Receipts** (Florian, 10 Dec 2026). A decision that is answered carries
`receipt`: a compact JWS the API can store with what it did, or hand to an
auditor or another service, who checks it without calling Zitadel.

- `requestDecision` and `getDecision` include it once the decision is
  `allow` or `deny`, and on every later status (an ask that became
  allowed, declined or expired; succeeded, failed, unknown). An open ask
  has none.
- It is signed with the project's token signing key, `kid` in the
  project's JWKS, header `typ` `decision-receipt+jwt`. Every access token
  verifier (the SDK's `verify`, the server's token verifier, the token
  exchange's subject check, introspection) already demands `typ` `at+jwt`,
  so a receipt is never taken as a token; a test proves that for each.
- Claims: `iss` (the project's back-channel issuer, as client tokens),
  `aud` (the API identifier), `jti` (the `decision_id`), `action`,
  `decision` (`allow` or `deny`, the answer it records), `rule`, `reason`,
  `caller` (`user_id`, `client_id`, `act`, `delegation_id`), `resource`,
  `context_sha256` (SHA-256, base64url, of the context as RFC 8785
  canonical JSON, so the context never travels in the receipt), `approvals`
  (`approver_id`, `answer`, `method`, `answered_at`), `iat` (when the
  decision was answered, so every read of one decision carries the same
  claims), and for an allow `valid_until` (the decision's `expires_at`).
  It has no `exp`, `sub` or `scope`: a receipt is a record that stays
  verifiable after the decision lapses, not a credential.
- It is signed when answered and never stored; the `authz` events stay the
  record. A receipt verifies while its key is in the project's JWKS;
  keeping old keys for verification is part of proof (Not in the MVP).
- One test vector, a context and its hash, is shared by the Go and
  TypeScript tests, so both canonicalize the same way.

**Free and paid.** The MVP builds all of it. The line, enforced later by
entitlement: an action without any `when` and with `approvals` of at most 1
is free; `when` conditions and `approvals` of 2 or more are paid (rules).

## 4. Approvals

An approval belongs to one decision. It is bound to the decision's action,
context, caller and rule as they were asked: an approver approves exactly
that and nothing else, once.

- `getApproval` `GET /approvals/{approval_id}`: the action, the context, the
  caller chain, the rule, `required`, `given`, the approvers who answered,
  `expires_at`, `status` (`pending`, `granted`, `declined`, `expired`), and
  `asked_by` {`client_name`, `user`} naming the agent and the user it acts
  for (no `user` when a client acts as itself), so the page can say
  "Claude for Ann Lee". Its names are read best effort: a name that cannot
  be read leaves its field out, `caller` keeps the IDs, and the approval
  still answers. `approve` and `decline` return the same shape.
- `approve` `POST /approvals/{approval_id}/approve` and `decline`
  `POST /approvals/{approval_id}/decline`: by a user of the project who
  holds `approver` on the API, signed in within the last 5 minutes with a
  passkey with user verification or through the company's identity
  provider ([ADR 097](../../adrs/097-authentication-requirements.md)
  sensitive action). One answer per person. Neither the user the decision
  acts for nor a person whose client acts may approve it: they get `403`
  `apv.self`, and a user without `approver` on the API gets `403`
  `apv.forbidden`. One decline ends the approval, and every closing
  (`granted`, `declined`, `expired`) is an `authz.approval.closed` event, so
  a destination tells the customer's systems (within about a minute on
  the cloud, where delivery runs every minute).

**The approval page** is a console route on the server's origin,
`<public base>/console/approvals/{approval_id}`, and that is the decision's
`approval.url`. It signs the approver in on the issuer of whoever may
approve: for an API's decision the derived issuer of the project's newest
primary deployment (a customer project's issuer is served only on its own
origins), for one of Zitadel's own operations the platform issuer. It
learns which from `getApprovalSignIn` `GET /approvals/{approval_id}/sign_in`,
which takes no credential and returns `{issuer, client_id}`. It is keyed by
the unguessable approval id and never takes an issuer from the URL, so it is
no open redirect; it answers `404` for an approval that is unknown or no
longer pending, and says nothing else about the project.

The client is built into every issuer, as the CLI's is: `client_id`
`<public base>/console/approvals/client.json`, public, PKCE, redirect
`<public base>/console/approvals/callback`, first-party (no consent),
answered from memory and never fetched. An issuer refuses an authorization
request for it without `prompt=login` or `max_age=0`, so every approval is
a fresh sign-in. Its tokens are good for `getApproval`, `approve` and
`decline` only: never the subject of a token exchange, never issued for an
API `resource`, refused by every other operation. The browser exchanges the
code at the issuer's token endpoint as a CORS simple request (form-encoded,
no custom header), so the app proxy answers no preflight. The page shows
the action, context, caller chain, rule and `given`/`required` in plain
words, approves or declines, and signs in again on `step_up_required`.
Approval inside the customer's product, through components, comes later.

**Zitadel's own operations use the same machinery.** An agent's call of an
operation that lets someone in or locks someone out answers with a
decision. The operations are `createGrant` and `deleteGrant` (project
admin, approver of an API, section 3), `createInvitation`,
`revokeDelegation`, `createMyPersonalAccessToken`, `setTeamConnection`,
`setTeamTrustedIssuer` and `createTeamMembership` (section 10),
`setUserPassword`, `createUserPasskeyRegistration`, `importUsers`
(imported users sign in at once with their password hashes or identity
links), `rotateApplicationClientSecret`, `createDestination` and
`deleteDestination` (silencing a project's destinations is how a hijacked
agent would hide what it does), and `addProjectOrigin` and
`removeProjectOrigin` on the platform project, or on any project for a
token issued on an identity assertion. An agent is any OAuth access token
a client holds for a person, from the code flow or an ID-JAG. A Console
session, a personal access token and a project secret are not asked in
the MVP; making a personal access token is. The platform's own
`applyLoginConfig` and `undoLoginConfig` stay refused to a token issued
on an assertion, with a bare `403` `auth.approval_required`.

- **The ask.** `403` `auth.approval_required` with
  `{decision_id, approval_id, approval_url}` under `details.details`, the
  slot every error's details use. The decision is recorded in the project
  the call targets (the path's `project_id`, else the `project_id` query
  parameter, else the platform), so its `authz` events are in that
  project's stream and reach its destinations. Its `api` is the audience
  the agent's token was issued for (Zitadel's API identifier, or the MCP
  endpoint's for a call through MCP), its `action` the `operationId`, and
  its `context`
  `{project_id, method, path, request_sha256}`, the hash over the
  RFC 8785 canonical JSON of `{method, path, query, body}`.
- **Who approves.** Out of the box the decision is `ask` with one approval
  by an admin of the target project, and the person the agent acts for
  may give it: that is their passkey on their own agent's act. A call that
  names no project (the person's own account, such as
  `createMyPersonalAccessToken`) is recorded in the platform, and only
  the person acted for may approve it. The
  exclusion above (neither the user acted for nor the actor approves)
  holds for an API's decisions only. A rule can ask for more, such as two
  admins other than the actor. Approvers sign in on the platform issuer,
  which `getApprovalSignIn` names for these decisions.
- **The retry.** The same call again (same user, client, operation and
  request hash) uses the granted decision once, and the decision then
  records `succeeded`, or `failed` when the operation answers an error. The
  operation's own authorization runs after the ask, so an approved call
  can still be refused, and its decision records `failed`. A retry while
  the approval is pending answers with the same approval; after a decline
  or expiry the next call opens a new one.
- **MCP.** Zitadel's MCP server sends the approval page as a URL-mode
  elicitation when the client speaks protocol `2026-07-28` and declares
  `elicitation.url`; any other client gets a tool error with the
  `approval_url` and a hint to call again once it is approved.
- **Rules.** A project can set rules for its own operations in the same
  `rules` shape, keyed by `operationId`, through its operation policies
  ([ADR 066](../../adrs/066-operation-policies.md)); that is how "the
  company's rules say the agent may revoke it" is written. The MVP has
  only the default rule.

## 5. Events

New event types. They are written in the transaction of the record they
describe, never best-effort, in a new category `authz`. Every one fills
`user_id` (the user acted for), `client_id` (who acts), `delegation_id` and
`grantor` in the envelope, and `correlation_id` with the decision id where
there is one.

| Event type | Entity | Payload |
| --- | --- | --- |
| `authz.delegation.created` | `delegation` | `type`, `resource`, `scopes`, `parent_id`, `expires_at` |
| `authz.delegation.revoked` | `delegation` | `reason`, `revoked_children` (count) |
| `authz.decision.allowed` | `decision` | `api`, `action`, `rule`, `resource`, `context`, `application_revision_id`, `relations` |
| `authz.decision.denied` | `decision` | as allowed, plus `reason` |
| `authz.decision.asked` | `decision` | as allowed, plus `approval_id`, `required` |
| `authz.approval.answered` | `approval` | `decision_id`, `answer` (`approve`, `decline`), `approver_id`, `method` (`passkey`, `sso`) |
| `authz.approval.closed` | `approval` | `decision_id`, `status` (`granted`, `declined`, `expired`) |
| `authz.outcome.reported` | `decision` | `outcome` (`succeeded`, `failed`), `detail` |
| `authz.outcome.unknown` | `decision` | `expired_at` |

`context` holds only the keys the action declares. `relations` lists each
`allowed(relation, object)` the rules asked, once and in order, as
`{relation, object, subject, allowed}`; it is absent when no rule asked one.
A consent keeps its `auth.consent.granted` event and gains `delegation_id`.

## 6. Destinations

A destination sends a project's events to the customer's own systems. Sinks
today are the operator's server config; a destination is the project's own
resource, and operator sinks stay for the platform.

- `createDestination` `POST /destinations`:
  `{ "name": "siem", "type": "webhook" | "otlp", "url": "https://..." }`.
  A webhook destination answers once with its generated `signing_secret`
  (`x-zitadel-returns-secret`). Creating one lets data out and deleting
  one silences it, so an agent's call of either asks a person (section 4).
- `listDestinations` `GET /destinations`, `getDestination`
  `GET /destinations/{destination_id}` (with delivery status: last
  delivered event, last error), `deleteDestination`
  `DELETE /destinations/{destination_id}`.
- Webhook delivery: `POST` of `{ "events": [ ... ] }`, each event in the
  shape `getEvent` answers, in order, at least once, with
  `Zitadel-Signature: t=<unix>,v1=<hex HMAC-SHA256 of "<t>.<body>">`.
  Retries back off; a destination that has failed for 24 hours is paused
  and says so in `getDestination`. An event can come more than once, so a
  receiver does an event's work once per `id`; `verifyEvents` (section 8)
  checks the signature and reads the events.
- OTLP delivery: one log record per event over OTLP/HTTP, the envelope as
  attributes and the payload as the body.

All events, unfiltered, are free. Filters, routing, redaction and retention
are paid and not in the MVP.

## 7. Undo ends what the change let in

Sessions, refresh grants and delegations record the login config version
they were issued under (`login_config_version`). `undoLoginConfig` of a
version that added a sign-in method, an identity provider, a client or an
API ends the sessions, refresh grants and delegations issued under that
version: `session.deleted` and `auth.token.revoked` with reason
`config_undone`, and `authz.delegation.revoked` with the same reason. A
client-credentials token has no record; it ends with its lifetime (at most
1h), and a decision for it is refused once its client is gone. A delegation
with no session (`id_jag`) records the version live when it was issued. Revoking a
grant or a delegation ends the tokens issued under it.

## 8. The TypeScript server SDK

A new package, `@zitadel/sdk-resource`, for an API or MCP server that
Zitadel protects. It runs on the Fetch API (`Request`, `Response`) and Node
18+, with no framework. Python follows with the same names in its own case.

```ts
import { createZitadelResource } from "@zitadel/sdk-resource";

const zitadel = createZitadelResource({
  issuer: process.env.ZITADEL_ISSUER,             // the project's issuer
  resource: "https://shop.example/mcp",           // the API's identifier
  clientId: process.env.ZITADEL_CLIENT_ID,        // one of the API's clients
  clientSecret: process.env.ZITADEL_CLIENT_SECRET,
});

const caller = await zitadel.verify(request);      // ZitadelCaller, or throws ZitadelUnauthorized
zitadel.unauthorized({ scope: "refunds.write" });  // 401 Response with WWW-Authenticate resource_metadata
zitadel.metadata();                                // the protected-resource metadata (RFC 9728)

const refund = await zitadel.decided(caller, "refund.create", { amount, currency, order_id }, async () => {
  return await payments.refund(order_id, amount);  // runs only on allow; its result or throw is the outcome
});
```

- `verify` checks the token against the issuer's JWKS, `aud`, `exp`, `typ`
  and `iss`: the configured issuer, or the project's back-channel issuer
  that client-credentials tokens carry (section 2), which it reads off the
  issuer's metadata as `jwks_uri` without `/jwks`. It returns `{ userId, clientId, act, delegationId, appUserId, scopes, token }`.
  `appUserId` is the application's own id of the user, from the token's
  `app_sub` (on-ramp.md §2). It is there only on a token for an API whose
  declaring application vouched for or imported the user, that is when the
  user has that application's `app:<slug>` identity link; a token with no
  user, or for a platform API, never has it. `userId` stays the Zitadel
  user either way.
- `decided(caller, action, context, run)` asks for a decision. On `allow` it
  runs `run`, reports `succeeded` with nothing, or `failed` when `run`
  throws, and returns `run`'s result. On `deny` it throws `ZitadelDenied`.
  On `ask` it throws `ZitadelApprovalPending` with the `decisionId` and the
  approval `url`; `decided(caller, action, context, run, { decisionId })`
  resumes it: it reads the decision, runs `run` once it is allowed, and
  throws the same error while it is still pending. `run` receives the receipt
  (`run(receipt)`), and `ZitadelDenied` carries it. `verifyReceipt(receipt,
  { context })` checks the signature against the JWKS `verify` uses, `typ`,
  `iss`, `aud` and, given the context, its hash; it returns the claims.
- `verifyEvents(request, { secret })` checks a webhook destination's
  delivery (section 6): the `Zitadel-Signature` HMAC with the destination's
  `signing_secret`, and a timestamp at most five minutes off
  (`toleranceMs`). It returns the events, or throws
  `ZitadelInvalidSignature`. This is how a customer's server hears that an
  approval closed (`authz.approval.closed`, section 4) without polling.
- `./mcp` exports `zitadelMcp(zitadel)`: the auth glue for the
  TypeScript MCP SDK, which serves the metadata, answers `401` with the
  right header, and turns `ZitadelApprovalPending` into a tool result that
  tells the agent a person must approve, with the URL.

## 9. Lanes

Each lane works on its own branch and opens pull requests into the MVP
branch `claude/project-thread-688sgh`. The review is at the end, on the MVP
branch's pull request into `main`.

| Lane | Builds | Owns | Needs first |
| --- | --- | --- | --- |
| Strip | Releases, deployments, previews and per-kind publishes out of the HTTP API, tests on `applyLoginConfig`, console down to sign-in, claim, consent, approval; docs and skills without the CLI | `endpoints/releases`, `endpoints/deployments`, previews, `apps/console`, `apps/docs` | nothing |
| Attach | Section 1, and the `verify` and metadata half of section 8 | `endpoints/schemas/application*`, `internal/oauth` resource and scope checks, `packages/sdk-resource` | nothing |
| Delegation | Section 2 (with ID-JAG on the platform issuer), and the trusted issuer of section 10 | `internal/oauth` grants, `endpoints/delegations`, team trusted issuers | Attach's `identifier` check |
| Decisions | Sections 3, 4 and 5, and `decided` in section 8 | `endpoints/decisions`, `endpoints/approvals`, `internal/authz` catalog, decision rules in `internal/policy` | Attach's `apis` schema |
| Enterprise | Section 10: a runtime OIDC connection on a team, written by an agent (epic 3354) | `endpoints/idps`, team connections | nothing |
| Operate | Sections 6 and 7 | `endpoints/destinations`, `internal/audit`, undo | nothing |
| Shop and harness | The sample product (web app, MCP server, support agent) and the agent eval that runs the story, restored from `apps/cli-skill-e2e` and pointed at MCP | `apps/demo-shop`, `apps/agent-e2e` | everything, against this page from day one |
| Views | Section 11: read-only MCP Apps views on Zitadel's own MCP server, and the approval view in `@zitadel/sdk-resource/mcp` | the views and their `ui://` resources in `apps/api/internal/mcp`, the approval view in `packages/sdk-resource` | Decisions' approval page for the approval view; nothing for the others |

Generated code (the bundled spec, the Go server and client, the TypeScript
client, the MCP tool list) is never merged by hand: a lane regenerates it
after each merge of the MVP branch.

## 10. Team connections

A business customer's own identity provider, on their team (story step 2,
epic 3354). One per team in the MVP.

- `setTeamConnection` `PUT /teams/{team_id}/connection` (`idp.write`):
  `template` (`okta`, `entra`, `google`, `oidc`), `display_name`, `issuer`,
  `client_id`, `client_secret` (write-only, stored encrypted, required the
  first time, kept when left out), `domains` (email domains, unique in the
  project), `enabled`, and optional `scopes`, `claim_mapping` and
  `verified_claims`, which the template fills. It answers the connection
  without the secret: `idp_id`, `slug` (`team.<team_id>`), `team_id`,
  `revision_id`, `template`, `issuer`, `client_id`, `client_secret_set`,
  `redirect_uris` (one per primary origin, to register at the provider),
  `enabled`, `domains`. `enabled: false` turns it off; there is no delete
  yet. It is one write, so the decision of section 4 can wrap it.
- `getTeamConnection` `GET /teams/{team_id}/connection` (`idp.read`).
- Sign-in: the default flow is unchanged. A flow step opts in once with
  `"team_connections": true` (it needs `sso_authenticated`, like
  `sso_providers`); the `zitadel-team-sso` skill has the agent add it to the
  steps after the email step, once per project. It then offers the
  enabled connection of the team the page hints (`createFlow`
  `hint.team_id`), else of the team whose `domains` hold the email's domain
  (`login_hint` or the typed identifier). A new user is created owned by
  the team and made a member of it only when their email is in the
  connection's `domains`. An existing account with the same email is never
  linked by that match: the person proves another factor, as today.
- Events: `idp.created` and `idp.updated` for the revision, and a new
  `team.connection.updated` (category `admin`, entity `team`; payload
  `idp_id`, `slug`, `template`, `issuer`, `client_id`, `enabled`,
  `domains`, `client_secret_changed`; never the secret).

Domains are not proven by DNS in the MVP; only a holder of `idp.write`
sets them, and that write asks a project admin first.

A team's **trusted issuer** lets its people reach the project's APIs from
an agent that signs identity assertions itself, without a sign-in
connection: Claude's "Claude-issued" Enterprise Managed Auth. One per team
in the MVP; section 2 has how the grant uses it.

- `setTeamTrustedIssuer` `PUT /teams/{team_id}/trusted_issuer`
  (`idp.write`): `issuer` (an `https` URL, matched as an exact string) and
  `enabled`. An issuer already trusted in the project, by a team connection
  or another team, answers 409. It answers `team_id`, `issuer`, `enabled`,
  and `tenant_id` (the `team_id`, which the customer's admin may paste into
  Claude's tenant field). It lets people in, so it asks a project admin
  first (section 4). `getTeamTrustedIssuer` `GET` (`idp.read`).
- Event `team.trusted_issuer.updated` (category `admin`, entity `team`;
  payload `issuer`, `enabled`).

## 11. Views (MCP Apps)

> The concept beyond the MVP (approval as a step of the customer's login,
> channels, packaging) is in [`mcp-apps.md`](mcp-apps.md).

Zitadel's own MCP server and `@zitadel/sdk-resource/mcp` show a few
read-only views inline in hosts that support MCP Apps (the extension of
SEP-1865; Claude does), so a person sees who an agent is, what it did and
what it asks for without opening the console. A host without the extension
gets the same tool results as text.

- A view is an HTML resource `ui://zitadel/<name>` with MIME type
  `text/html;profile=mcp-app`: one self-contained file, no outside domain
  in its `_meta.ui.csp`, linked from a tool through `_meta.ui.resourceUri`.
  It reads its data through the host (`tools/call`) with the connection's
  own credential, so it shows nothing the token cannot read, and no view
  holds a credential of its own.
- Views only read. A view may call only the tools whose
  `_meta.ui.visibility` includes `app`, and those are read tools: every tool
  that creates, changes or deletes is `["model"]`, so a view cannot act,
  even one that renders hostile text from a project. Project text is always
  rendered as text, never as HTML.
- A passkey never runs inside a view (a host grants a view no WebAuthn). A
  view that leads to an approval opens the approval page (section 4) in the
  browser with `ui/open-link`.

On Zitadel's own MCP server:

- `user`, linked from `getUser`: the user card. Attributes, status, teams,
  passkeys and sessions, and the user's active delegations (which agents
  act for them, since when, through which grant).
- `events`, linked from `listEvents`: the page of events the call returned,
  newest first, with actor, subject and decision. Filtered by a user, it
  is that user's recent events as actor or as subject. A host shows it
  beside every `listEvents` result, so it renders any page, not only a
  user's.
- `who-allowed`, linked from `getDelegation`: the chain behind an agent's
  act. The client, the user it acts for, the delegation and how it was
  granted (consent, exchange, or `id_jag` with its issuer), the decisions
  under it with their rules, and the approvals with who approved. It names
  `revokeDelegation` for the agent to call; it does not call it.

In `@zitadel/sdk-resource/mcp`:

- `approval`: MCP Apps links a view from the tool definition, not from a
  result, so a tool whose calls may wait for an approval opts in with
  `_meta: mcp.approvalView` (`ui://zitadel/approval`). The result
  `zitadelMcp` makes from `ZitadelApprovalPending` keeps its text for the
  agent and adds `structuredContent.approval` (`decision_id`, `url`,
  `status`, `action`, `context`, `rule`, `required`, `given`,
  `expires_at`). The view shows the action and context in plain words, the
  rule and `given`/`required`, and an Approve button that opens the
  approval URL. It follows the status through the app-only tool
  `zitadel_approval_status` the SDK registers, which reads the decision
  with `readDecision` and runs nothing, and when the approval is granted it
  tells the host (`ui/message`) so the agent retries.
- `readDecision(caller, decision_id)` answers only for the caller the
  decision was asked for: the decision's user must equal the caller's user,
  and a decision without a user matches only a caller without one. Any
  other decision reads as `denied`, so a view cannot learn another
  caller's decisions by guessing ids.

## Not in the MVP

SCIM inbound, SAML, proof (point-in-time authority, signed history),
stream shaping, approval inside the customer's product, cross-application
token exchange, exchanging a session token of the SDK's sign-in widget,
Python SDK, entitlement checks, Terraform and CI, Claude's express setup
of a trusted issuer, team connections trusted as ID-JAG issuers on the
platform, views that change anything.
