# ADR 082: Zitadel as an OAuth 2.1 and OpenID Connect Server

> **Status:** Accepted
> **Date:** 2026-10-24
> **Accepted:** 2026-11-06
> **Context:** What Zitadel offers as an OAuth 2.1 and OpenID Connect server,
> and which part the server, the SDKs, the web components and the customer's
> configuration each own.
> **Builds on:** [ADR 081](081-customer-hosted-login-and-oidc-provider.md),
> which runs the authorization server on the server with the login
> application's origin as its issuer, [ADR 037](037-token-lifecycle.md), which
> fixes token formats, lifetimes and rotation, and the
> [identity model](../design/api/identity-model.md), which names the
> applications, clients and APIs this server serves.
> **Adopts:** the application half of the
> [identity model](../design/api/identity-model.md), which supersedes the app
> half of [`identity-surface.md`](../design/cli/identity-surface.md), and the
> IdP connection's shape, one document for the file and the API
> ([IdP area 1](../design/idp/1-resource-model.md)).
> **Related:** [ADR 029](029-cryptography-secrets-and-key-lifecycle.md),
> [ADR 032](032-permission-catalogs.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 039](039-signing-key-rotation-and-incident-response.md),
> [ADR 062](062-per-environment-variables-and-secrets.md),
> [ADR 064](064-cli-resource-commands.md),
> [ADR 068](068-project-is-the-data-boundary.md),
> [ADR 070](070-cli-auth-method-toggles.md),
> [ADR 078](078-abuse-prevention-in-layers.md)
>
> **Amendment (2026-11-11) — [D42](../design/decisions.md),
> [Console ADR 0004 §1](../../apps/console/docs/adrs/0004-console-deployment-modes.md#1-every-bootstrapped-deployment-has-one-reserved-platform-project):**
> an application on the reserved platform project signs people in to the
> platform itself (the Console, the CLI, MCP clients acting on Zitadel), never
> a customer's end users. Declaring one there in a release, or registering one
> through the API, asks for the project's admin role, as its other
> configuration does.
>
> **Amendment (2026-11-13), [identity model](../design/api/identity-model.md#one-call):**
> the web preset fills the authorization code grant only, and refresh tokens
> are opt-in (§3), as step 2 of the recommended sequence already says.
>
> **Amended 2026-11-23** (§2, §7): the token endpoint refuses a
> `code_verifier` for a request that sent no `code_challenge`, and its
> response has no `scope` while the server grants none. §7 lists what it
> checks before a code becomes an access token. A replayed code revokes
> nothing, and an access token never outlives its session. A client that
> fails to authenticate gets `401 invalid_client`, with the Basic challenge
> only when it sent Basic credentials. The code names the deployment that
> served its request, so a declared client authenticates against that
> deployment's variable (zitadel/nextgen#2796).
>
> **Amended 2026-11-25** (§7, §8, §11, open questions 7 and 8): every call
> made for a user names who acts, in every project's tokens: a token issued
> for a user on behalf of another principal carries `act`, and no token hides
> its actor (§7). A consent is a delegation: one record per user, client and
> API, holding a set of scopes, with a `delegation_id` that its tokens and
> their events share. Token exchange is delegation, never impersonation.
>
> **Amended 2026-12-01** (§9): the platform project's issuer admits any
> client that presents a client ID metadata document, by default, and an
> operation policy ([ADR 066](066-operation-policies.md)) narrows which. What
> no policy switches off is listed in §9. A customer project keeps both
> registration paths off until its OAuth settings turn them on, and dynamic
> client registration still needs a login-only issuer everywhere.
>
> **Amended 2026-12-01** (§2, §7): refresh tokens are issued, to a request
> that was granted `offline_access`, and rotate as
> [ADR 037](037-token-lifecycle.md#refresh-token-rotation--replay-detection)
> has it since the same day. The token response names `scope` whenever the
> request was granted any. A token request may name the `resource` of its
> grant again and no other. §7 says what a refresh checks.
>
> **Amended 2026-12-01** (§2, §9): the first client documents are read as
> §9 has it, with `none` as the one authentication method: a document that
> offers only `private_key_jwt` is refused until the token endpoint reads a
> client's key. Every answer of the authorization endpoint carries `iss`,
> its own error redirects too, and the metadata says so.
>
> **Amended 2026-12-01** (§9): until an operation policy narrows which
> client documents the platform's issuer admits, a server setting turns
> them off as a whole: `oauth.client_documents`, on by default. A policy's
> settings are numbers, booleans and enumerated strings
> ([ADR 066](066-operation-policies.md)), so one that names the admitted
> hosts needs a setting that holds a list, which that ADR does not have
> yet.
>
> **Amended 2026-12-01** (§9): the policy is `auth.client.admit`, with the
> list of admitted hosts as its first setting, since
> [ADR 066](066-operation-policies.md#amendment-2026-12-01-a-setting-may-hold-a-list-of-strings)
> lets a setting hold a list. The platform project's comes from the
> server's `oauth.client_document_hosts`.
>
> **Amended 2026-12-02, Proposed** (§8, §9):
> [a consent is remembered](#amendment-2026-12-02-remembered-consent). A
> client whose identity is assured is asked once for the scopes it names,
> unless it names one that returns a credential; one that returns to the
> person's own device is asked each time, with the person's last choice
> ticked.
>
> **Amended 2026-12-02** (§5, §8): the person chooses which of the
> requested scopes to grant on the consent step, and only reading starts
> ticked; an API's scope may declare its access and group, and the words for
> its scopes come from the app that asks for consent; see
> [the amendment](#amendment-2026-12-02-the-person-chooses-the-scopes).
>
> **Amended 2026-12-03, Proposed** (§7, §9):
> [a grant outlives its session](#amendment-2026-12-03-what-ends-a-grant).
> It ends after 30 days without a refresh or 90 days after it was given, and
> otherwise only when its user is deleted or deactivated, its consent or the
> grant is revoked, a replaced token is reused, a password is set for the
> person, or its client is gone. Signing out and changing one's own password
> end none. The Console origin's content security policy, not a login-only
> host, replaces §9's reliance on the session.
>
> **Amended 2026-12-22** (§2, §7, §10, §11):
> [a client may bind its tokens to a key](#amendment-2026-12-22-tokens-bound-to-a-clients-key)
> with DPoP. A client that sends no proof gets bearer tokens as before. A
> bound token is refused without a proof of its key, at the API and at the
> MCP endpoint.
>
> **Amended 2026-12-30, Proposed** (§3, §5):
> [an application may hold only APIs](#amendment-2026-12-30-an-application-may-hold-only-apis),
> and an API can list clients of other applications that may ask for its
> tokens.

## TL;DR

- The server runs the protocol, the server SDK is its front door in the
  customer's application, `<zitadel-login>` renders every page the protocol
  needs, and configuration decides what tokens contain.
- OAuth 2.1 with OpenID Connect: the authorization code flow for every client,
  with PKCE required for public clients and optional for confidential ones,
  client credentials for services, rotating refresh tokens. No implicit or
  hybrid flow and no password grant.
- An Application is one document whether a file or an API call writes it, as
  an IdP connection is: the developer's own applications are files in the
  release, a customer's applications and dynamically registered clients are
  data. An application holds its clients and the APIs it serves, with their
  scopes and claim rules; the project's OAuth settings are a file too.
- Claims come from the user schema, from rules, and from a signed hook per
  protected API that the server calls in the customer's backend, never from
  the browser.
- The first release serves a confidential web application through an OAuth
  server. OpenID Connect, public clients, protected APIs and MCP follow.
- Every decision a developer makes has a file, a command and an SDK call or
  element (§12), where an agent finds flows and schemas.

## Context

ADR 081 decides where the authorization server runs and how a request reaches
the login page and completes. It leaves out the client resource, claims and
what MCP clients need, and none of that exists yet. The glossary calls an
OAuth client an *app* that lives in a project, and the identity model left
the name open; it is settled as *Application*, the software, which holds its
clients. The API has no application resource yet, ADR 036 puts an
application's client credentials out of scope, and ADR 037 fixes token
formats without saying what goes into them. The
[configuration surface](../design/platform/configuration-surface.md#the-split-config-vs-resources)
puts client definitions and machine credentials on the data plane and
everything that describes behavior in config, and keeps allowed redirect URI
patterns in config, which no one resource can satisfy.

Two documents already draw the line this ADR needs. ADR 064 §1 decides config
against data by owner, and names a customer-managed SSO connection as a
resource that needs both paths. The
[identity model](../design/api/identity-model.md#code-or-api) splits
applications that way: the developer's own as files in the release,
team-owned applications and third parties that registered through the API.
The IdP connection ships the shape both ask for: `.zitadel/idps/<slug>.json`
is the body of `POST /idps`
([`create-idp-request.yaml`](../../apps/api/api/openapi/endpoints/idps/create-idp-request.yaml)),
the CLI syncs the file, a role writes the API, and the server stores one
resource either way.

Customers building MCP servers ask for OAuth 2.1 and dynamic client
registration ([#375](https://github.com/zitadel/nextgen/issues/375)). MCP's
[authorization spec](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
requires OAuth 2.1 and resource indicators, recommends client ID metadata
documents, and keeps dynamic registration only for backwards compatibility.

## Decision

### 1. Who owns what

| Part | Owns |
|---|---|
| Server | Validating requests, running the flow, generating and signing tokens with the project's keys (ADR 039), and storing applications, consents and refresh tokens. |
| Server SDK, in the customer's application | The front door at the issuer (ADR 081 §7), verifying the server's tokens for the application's own APIs, and serving the claims hook (§6). |
| Web components | `<zitadel-login>` renders sign-in, account choice and consent as steps of one flow (ADR 081 §11). A connected-apps component (working name `<zitadel-connected-apps>`) lists and revokes a user's consents. |
| Configuration, in the release | The project's OAuth settings (§12) and the developer's own applications with their APIs, scopes, claim rules and hooks (§3, §5, §6). |
| Data, through the API | A customer's applications, third parties added in the Console and dynamically registered clients (§3, §9), consents and refresh tokens. |

A component decides nothing a token says, because the user controls the
browser. Where one kind of resource can have either owner, the owner decides
the path, as ADR 064 §1 has it for SSO connections, and the resource is one
document either way: a file the CLI syncs, or the same document an API call
writes. Each path has one writer: a declared resource is read-only outside
`deploy` (ADR 064 §3), and a registered one is never in `.zitadel/`.

### 2. Protocol profile

- **Authorization code for every client.** PKCE (`S256`) is required for
  public clients and optional for confidential ones
  ([RFC 9700 §2.1.1](https://www.rfc-editor.org/rfc/rfc9700#section-2.1.1)),
  and the SDK and `setup --sign-in-with` always send it. OAuth 2.1 requires
  PKCE for every client; this profile does not require it for confidential
  clients, so that an existing confidential client on the OAuth 2.0 code flow
  connects without a change. A token request that sends a `code_verifier` for
  an authorization request without a `code_challenge` is refused, so an
  attacker cannot strip PKCE from a request
  ([RFC 9700 §2.1.1](https://www.rfc-editor.org/rfc/rfc9700#section-2.1.1)).
  Redirect URIs match exactly; a native
  application's loopback redirect may use any port (RFC 8252). Responses carry
  `iss` ([RFC 9207](https://www.rfc-editor.org/rfc/rfc9207), ADR 081 §9).
- **Refresh tokens** rotate on every use (ADR 037). A third-party client gets
  one only when the user consents to `offline_access`.
- **Client credentials** for service applications.
- **DPoP** ([RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)) for every
  client that wants it: tokens
  [bound to a key of the client's](#amendment-2026-12-22-tokens-bound-to-a-clients-key).
- **No implicit or hybrid flow and no password grant.**
- Discovery (ADR 081 §6), JWKS, userinfo, refresh token revocation (RFC 7009)
  and RP-initiated logout. APIs validate access tokens as JWTs against the
  issuer's JWKS. Introspection (RFC 7662) comes in step 5: an API's named
  clients ask whether a token still stands, and the server answers from the
  token and the consent and revocation state, since ADR 037 stores nothing
  for access tokens.

**Until OpenID Connect ships** (step 3 of the
[Recommended sequence](#recommended-sequence)), the server is an OAuth server
only:

- It issues no ID token and serves no userinfo.
  `/.well-known/openid-configuration` stays reserved (ADR 081 §7) and answers
  404, while `/.well-known/oauth-authorization-server`
  ([RFC 8414](https://www.rfc-editor.org/rfc/rfc8414)) answers from step 2.
- `openid` is not in `scopes_supported`. A standard scope the server does not
  serve yet is ignored. The token response returns the granted `scope`
  ([RFC 6749 §3.3](https://www.rfc-editor.org/rfc/rfc6749#section-3.3)) once
  the server grants one. Until then it grants none, and the response has no
  `scope` member, because RFC 6749 cannot express an empty scope. An
  API's unknown scope still ends the flow with `invalid_scope` (§5, once
  protected APIs ship in step 5).
- Step 2 signs with EdDSA only. This deviates from
  [RFC 9068 §2.1](https://www.rfc-editor.org/rfc/rfc9068#section-2.1), which
  requires RS256 among the supported algorithms. The docs name libraries
  that verify EdDSA, and the e2e lane uses one. RS256 arrives with ID tokens
  in step 3, or sooner for a customer whose library cannot verify EdDSA.

### 3. Applications

An application is one document, in the shape of
`.zitadel/applications/<slug>.json`, whoever writes it, as an IdP connection
is ([IdP area 1](../design/idp/1-resource-model.md)): the file is the body of
`POST /applications`. That call creates the application when its slug is free
in the project. It revises a registered application only when its owner calls
it, and never a declared one, whose one writer is `deploy` (§1). The slug is
unique in the project across declared and registered applications, and is
what a flow's `audience.app_ids` and branding name. An application holds the
clients its document lists and the APIs it serves (§5); a client that
registers itself references it from a record of its own (§9).

Each client has a `client_id`. The CLI generates one for each new client and
writes it into the file, so it can show the id before any deploy; a client
without one gets an id the server generates. A CLI-generated id never takes
the server's form, `client_` or `dcr_` followed by an id. Either way the id
is fixed for life, unique in the project and never reused. The release build
and `POST /applications` refuse a new client whose `client_id` takes the
server's form, and a body that changes an existing client's id. A
server-generated id sent back unchanged in an update is accepted.

Who owns the application decides the path (§1):

- **Declared:** the developer's own applications, the login application and
  its relying parties (ADR 081 §12) among them, are files in the release,
  validated against `.zitadel/meta/application.json`. The release build and
  `zitadel deploy` refuse a file whose slug a registered application in the
  project already holds, with a defined error that names the slug; moving a
  registered application into the release is an explicit step (open
  question 6).
  `zitadel application create` writes the file locally and does not deploy;
  updating an application is editing its file, then `zitadel deploy`. The
  CLI syncs the file with a `ResourceSyncer` like the connection's, mutable
  by slug. The server stores an immutable revision per edit under a stable
  application id, as it does for connections. The release pins one revision.
  `client_id` is an identity field, so no revision can change it.
  Removing a file drops the application from the next release, and once that
  serves the issuer, its grants end at their next refresh (ADR 081 §10).
  Whether removing the file also deletes the stored document is open;
  [#1013](https://github.com/zitadel/nextgen/issues/1013) decides it for
  connections and applications together.
  `deploy --dry-run` shows a redirect URI change before it ships, and a
  staging project gets the applications from the release instead of by hand.
- **Registered:** some applications and clients are data. These are a
  customer's application that the product's own UI creates through the API,
  a third party an operator adds in the Console, and a client ID metadata or
  dynamically registered client (§9). They are never in `.zitadel/`. A
  registered application uses the same document as a declared one, and is
  resolved live at its newest revision; no release pins it.
  `zitadel application create --registered` and `POST /applications` write
  registered applications, as `idp create` does for connections. A
  registered application records its owner: the principal that created it,
  and its team once team ownership ships (§11), which widens who may revise
  it. A conflict on its slug names no other application.

The credential is never in the file. A declared client authenticates with
`private_key_jwt`, its public key in the file, or with a client secret the
file names as a project variable, `"secret": "${{ SHOP_WEB_CLIENT_SECRET }}"`.
The developer picks the variable name; `zitadel application create` proposes
one, and the release build refuses a name another client in the project
already uses. The server reads it from the project's variables when the
client authenticates (ADR 062).
`zitadel application create` neither generates nor publishes a value: the
developer sets one with `zitadel variable set <NAME> --secret` and puts the
same value in the backend. Its `next_commands` are that `variable set` for a
confidential client, then `deploy --dry-run` and `deploy -m` (ADR 064 §8,
ADR 070 §2). For a registered confidential client, `POST /applications`
generates the first secret, returns it once and stores only its hash.
Credentials become a resource of their own later, for rotation (§11).

| Preset | Client type | Authenticates with | Grant types |
|---|---|---|---|
| Web | confidential | client secret or `private_key_jwt` | authorization code (refresh token opt-in) |
| SPA or native | public | PKCE only | authorization code, refresh token |
| Service | confidential | client secret or `private_key_jwt` | client credentials |

A preset fills a client's fields when the CLI or the Console writes it, and
is not stored. A web client that wants refresh tokens adds `refresh_token`
to its `grant_types`. A client keeps its `type`, public or confidential,
and its other fields, never the preset, so declared, registered and imported
clients share one shape. Any confidential client can later be a principal
([identity model](../design/api/identity-model.md#principals)). A client has
no `protocol` field: an OpenID Connect client is an OAuth client that asks
for `openid`, as in RFC 7591 and OpenID Connect Dynamic Registration, so a
client created before OpenID Connect ships needs no migration.

The party is a field of each client. A declared application's clients are
**first-party** unless the file says otherwise, and skip consent unless the
request asks for it. On the platform project's issuer the deployment's
configuration names the clients that skip consent instead
(`oauth.first_party_clients`, [ADR 094](094-project-permission-model.md) §8). A registered application's clients are **third-party**
unless the role that registers them says otherwise. A client that registers
itself (§9) is always third-party, whatever application it references, and
always gets consent. Consent shows the requesting client's name and its
redirect host, and the API it asks for, as the resource. The document also
carries what ADR 081 leaves to the application: the APIs it may call (§5),
its consent policy and whether account choice shows on a live session
(ADR 081 §11), and a token lifetime (open question 3). An MCP server is not a
kind of application; it is a protected API an application holds (§10).

### 4. Issuer and deployment without a browser

A client credentials request has no authorization request to fix its issuer
(ADR 081 §5). Its issuer is the one its token endpoint's path names
(ADR 081 §6), under the same rule: a primary origin or loopback, never the
server's own origin or a preview. It resolves the newest deployment to that
origin, as a flow on that origin would, never from the request's `Origin`
header. There is no project default target: a caller with no `Origin` is
served the project's newest primary deployment
([ADR 085](085-which-release-serves-a-request.md)), but a client credentials
request still resolves from its issuer. A refresh keeps the issuer of its
refresh token and resolves the newest deployment to it, never widening the
grant (ADR 081 §10). The authorization endpoint resolves a deployment from
the origin it reached, since a declared application and its redirect URIs
are in the release (§3), and the flow it opens seals that deployment.

### 5. Protected APIs and scopes

- The OpenID Connect scopes `openid`, `profile`, `email`, `address`, `phone`
  and `offline_access` are built in.
- A **protected API** is a config inside its application's document (§3), an
  entry of its `apis`, not a file of its own. It names the API's identifier
  (its canonical URI), the scopes it defines with the text keys their consent
  lines use (§8), its access token lifetime, its claim rules and its claims
  hook (§6), whether third-party clients may request it, and the clients
  that may introspect its tokens (§2). A first-party client calls the APIs
  its application lists; a third-party client may request only APIs open to
  third parties, and consent covers the rest.
- Since a declared application's APIs and scopes are config, the flow checks
  them against the deployment it seals (ADR 081 §10), and an unknown one ends
  it with `invalid_scope` or `invalid_target`.
- An access token requested with `resource` is for exactly one API. The
  client names it with the `resource` parameter (RFC 8707), which MCP clients
  always send, and the token's `aud` is the API's identifier. A request
  without `resource` gets an access token whose `aud` is the client's
  `client_id`. Its `sub` is the user, or the client under client
  credentials. It is for the client's own backend and, once OpenID Connect
  ships, for userinfo. ID tokens never carry `typ: at+jwt`, so
  `protectResource` and any verifier of a no-resource token require it
  ([RFC 9068 §4](https://www.rfc-editor.org/rfc/rfc9068#section-4)). A
  request that names several resources fails.
- The server SDK verifies access tokens for the APIs its application hosts
  against the issuer's JWKS (ADR 081 §14), and serves their protected-resource
  metadata (RFC 9728) under `/__nextgen`, named in `WWW-Authenticate`
  (RFC 9728 §5.1), so the application gives up no third root path. This
  answers ADR 081's open question 5.

### 6. Claims

What a token says is decided on the server, where it is signed, in three
layers:

1. **Standard claims** come from the user schema. A property's `x-claim`
   names the claim it releases
   ([`user-property.json`](../../apps/api/api/openapi/endpoints/schemas/user-property.json)),
   beside `x-identifier` and `x-unique`, and the default schema gains them
   (`givenName` → `given_name`, and so on). Each scope the token carries
   releases its claims (OpenID Connect Core §5.4).
2. **Claim rules** add claims for a scope or an API, from a user property or
   a constant: a scope's rules in the project's OAuth settings (§12), an
   API's in its entry of the application's document (§5).
3. **The claims hook** covers what rules cannot reach. A protected API may
   name an HTTPS hook that the server calls while it generates a token for
   that API, with the user, the client, the scopes and the API, under the
   same fetch guards as §9. The server signs the call with the project's key;
   the server SDK serves the hook under `/__nextgen` from a handler the
   developer owns (§12) and checks the signature against the issuer's JWKS.
   The hook returns claims to add. It has a short timeout, and if it fails,
   the token request fails, unless the API's entry says its hook claims are
   optional; then the server generates the token without them and records
   the failure. So a slow backend fails the tokens of one API, never every
   sign-in, and a token never silently lacks a claim the customer relies on.

Rules and the hook cannot set reserved claims (`iss`, `sub`, `aud`, `exp`,
`iat`, `nbf`, `jti`, `azp`, `client_id`, `scope`, `nonce`, `auth_time`, `acr`,
`amr`, `sid`, `cnf`), and what they add has a size limit.

### 7. Tokens

ADR 037's rules hold: access tokens are short-lived JWTs, in RFC 9068's
profile (`typ: at+jwt`); refresh tokens are opaque and single-use; opaque
access tokens stay out of scope. Tokens are signed with the project's keys
(ADR 029, ADR 039): EdDSA from the first release, RS256 always offered once
ID tokens ship, since OpenID Connect Discovery requires it, and a client or
an API may choose ES256. `sub` is
the user's ID, and ID tokens carry `sid` so that back-channel logout can
follow.

An authorization code lives one minute and is redeemed once: a redemption
that finds the code uses it up, whether it succeeds or is refused. The token
endpoint issues an access token only when all of these hold, checked in this
order:

- the client that authenticated is the client the code was issued to;
- the code has not expired;
- `redirect_uri` is the authorization request's, as the same string;
- the `code_verifier` matches the request's `code_challenge`, is present when
  the request sent one, and is absent when it did not (§2);
- the release the request was served from is not revoked;
- the session the code was issued for is still active and belongs to the
  code's user;
- that user is active.

The access token expires after five minutes or when the session expires,
whichever is earlier, and `expires_in` says when. An authorization request
that has expired gets no code.

An authorization code is `<deployment_id>.<random>`: the ID of the
deployment that served its authorization request, then 32 random bytes. The
server stores the hash of the whole code, so a code with a changed prefix
finds nothing. The prefix only names a deployment and is not a credential.
It tells the token endpoint which deployment serves the client, because a
token request comes from the client's backend and names no deployment
otherwise. A registered client is checked against its stored secrets and
ignores the prefix. A declared client is checked against the variable its
`secret` names, as the deployment the code names froze it. A code that names
no deployment, a deployment the project does not have, one whose release was
revoked, or one that does not serve the client, is refused like an unknown
client (zitadel/nextgen#2796).

A client that fails to authenticate gets `401` with `invalid_client`, and
an unknown client gets the same body as a wrong secret. The answer carries
`WWW-Authenticate: Basic realm="oauth"` only when the request sent HTTP
Basic credentials, as
[RFC 6749 §5.2](https://www.rfc-editor.org/rfc/rfc6749#section-5.2) asks: a
browser may open its own login dialog for the challenge.

An unknown code, or a code sent to another project's token endpoint, is
refused without being used up or recorded. The token endpoint does not read
the project's OAuth settings: a code issued before OAuth was turned off stays
redeemable for its minute, and revoking the release stops it.

A refused redemption is recorded as `auth.request.exchange.failed` with the
reason. A replayed code is refused and revokes nothing.
[RFC 6749 §4.1.2](https://www.rfc-editor.org/rfc/rfc6749#section-4.1.2) asks
to revoke the tokens issued for a code that is used twice, when possible.
ADR 037 stores nothing for access tokens, and a refresh grant does not
record the code it came from, so a replayed code does not end it yet.

**Amended 2026-12-01.** A token request that names a `resource` must name
the one its authorization request named
([RFC 8707 §2.2](https://www.rfc-editor.org/rfc/rfc8707#section-2.2)); any
other is `invalid_target`, and on a code it is recorded with the reason
`resource_mismatch`.

A refresh (`grant_type=refresh_token`) is answered with an access token and
the refresh token that replaces the one presented. Before that the endpoint:

- reads the issuer from the refresh token and resolves the newest
  deployment to it (§4), which is the deployment a declared client's secret
  is checked in. An issuer whose authorization server is off by now, or
  whose release was revoked, serves no grant: unlike a code, which lives a
  minute, a grant would otherwise outlive the switch;
- authenticates the client as for a code, and a public client by its client
  ID alone, which is why its refresh tokens rotate;
- checks that the token is the client's, that the session the grant was
  given in is still active and its user's, and that the user is active;
- drops from the grant every scope its API no longer defines (ADR 081 §10).
  A `scope` parameter narrows that answer's access token to some of the
  granted scopes and leaves the grant as it is; a scope the grant does not
  hold is `invalid_scope`.

Every refusal of the token is `invalid_grant` with one description. The
refresh token is sealed with the project's token key (ADR 037) and read as
one only when that key sealed it as one, so a session token, which the same
key seals, is none, and a refresh token is no bearer for the API.

#### A token issued for a user names who acts

**Amended 2026-11-25.** Every call made for a user names who acts: a token
issued for a user on behalf of another principal carries `act`, and Zitadel
issues no token that hides its actor. This holds for every project's tokens,
a customer's and the platform project's alike.

A delegation is a user's consent to a client (§8), a token exchange (§11), or
an operator's act-as that the user did not grant. It has one `delegation_id`,
which the consent record, the tokens and every event share.

There is no impersonation. A support or admin act-as is a delegation the user
did not grant, named and recorded as one.

What an API does with such a token is its own. The management API resolves
and records it as
[ADR 033 §3](033-internal-permission-management.md#3-delegation) and
[§5](033-internal-permission-management.md#5-audit-trail-and-grant-provenance)
say. A customer's API reads it from the token; which permission claims that
token holds is open in
[ADR 034](034-external-permission-management.md#open-questions).

### 8. Consent

A consent records that a user let a client use some scopes. It is kept per
user, client and API, as one record holding a set of scopes, and is called a
consent because ADR 032 uses *grant* for permissions. A consent is a
delegation (§7): it carries a `delegation_id`, which the tokens issued under
it and their events share. The flow engine inserts the consent step (ADR 081 §11) when
a third-party client asks for scopes the user has not consented to, and
whenever a request says `prompt=consent`, and on every request for an
application whose document says so (§3). The scope descriptions on the
screen come from the API's entry (§5), translated with the release.

A user lists and revokes their consents through me endpoints, which use the
session cookie like the other me endpoints (ADR 036); the connected-apps
component calls them. Revoking a consent revokes the client's refresh tokens
for that user.

### 9. Registration

- **Declared or registered:** in files, or through the API, the Console or
  `zitadel application create --registered` (§3), first- and third-party
  alike.
- **Client ID metadata documents:** a client uses an HTTPS URL as its
  `client_id`, and the server fetches and validates the JSON document behind
  it when an authorization request names it: HTTPS only, no private or
  special-use addresses, limits on size and time, and caching. Such clients
  are third-party.
- **Dynamic client registration** (RFC 7591), kept for compatibility with
  clients that register no other way.
- In a **customer project** both are **off by default**, because open
  registration is an abuse surface (ADR 078); the project turns them on in
  its OAuth settings (§12). A customer decides whether third parties may ask
  its users for anything.
- The **platform project's issuer admits client ID metadata documents by
  default.** Its API and its MCP endpoint (§10) are what an agent connects
  to, and an agent a person picked connects without anyone registering it
  first. Dynamic client registration stays off there by default.
- **An operation policy narrows admission** (ADR 066): which document URLs
  or hosts are admitted, whether a client that returns to a loopback address
  is, and which scopes a client nobody vouched for may ask. Without a
  published policy every client document is admitted. A client the policy
  names is one the project vouches for.
- The policy is **`auth.client.admit`**
  ([catalog](../design/policies/catalog.md#client_admission)). Built is its
  list of admitted hosts, `document_hosts`: the server asks it before it
  fetches a document, so a host it does not name is never contacted, and
  again at every refresh, so a client it stops naming is refused there and
  its grant ends
  ([amendment of 2026-12-03](#amendment-2026-12-03-what-ends-a-grant)). The
  platform project's policy is the server's `oauth.client_document_hosts`,
  deployed with the platform's release at start. Loopback clients and
  scopes are not settings yet.
- **What no policy switches off** for a client that is admitted and not
  vouched for:
  - Consent on every request while its answer goes to a loopback address
    or a private-use scheme: what the person consented to only ticks the
    step's lines
    ([amendment of 2026-12-02](#amendment-2026-12-02-remembered-consent)).
    A client whose answer goes to an `https` host is asked once for the
    scopes it names, as any client is, unless it names one that returns a
    credential.
  - The consent screen shows the host that serves the client's document and
    the host its answer goes to, and says so when that host is a loopback
    address: any local program can present another client's document and
    listen there.
  - Its tokens and refresh tokens end with the session they were issued in.
  - The document is fetched from public addresses only, without following a
    redirect, within a size and a time limit, and a failed fetch is never
    cached.
- A client registered either way **belongs to the issuer's project**, which
  answers #375's question of how dynamically registered clients map to
  projects. It registers at the project, since an endpoint per application
  would need an issuer per application. It is a record of its own that
  references the application and the API its first authorization request
  names as `resource`, as MCP requires. The application's document never
  lists it, so a deploy never revises or removes it, and each path keeps one
  writer (§1). Its consents and refresh tokens are kept with its own record.
  It stays third-party (§3), and a later request for another application's
  API is refused. Until its first request it belongs to no application,
  where [#1283](https://github.com/zitadel/nextgen/issues/1283) has every
  client belong to one.
- Dynamic client registration needs a **login-only issuer**, and so does
  either path in a customer project. Any script on the issuer's origin acts
  with the user's session (ADR 081's risks), so with open registration it
  could bring its own client, accept that client's consent itself and keep a
  refresh token. The release accepts either switch only when the OAuth
  settings declare the issuer login-only; the SDK then serves the login page
  with a strict content security policy and `frame-ancestors 'none'`, and
  `doctor` warns when the application serves other pages.
- The platform project's issuer admits client documents **without a
  login-only host**, on these grounds: a script on that origin already holds
  the person's session and everything it reaches, and a token or refresh
  token issued to a client it approved ends with that same session, so
  approving a client gains it nothing it does not have. This holds only
  while the rule above on tokens does, which is why no policy switches it
  off. A login-only host for the platform's issuer stays the stronger
  design, and can replace this without a client noticing more than a new
  issuer.

### 10. MCP

An MCP server is a protected API an application holds (§5); its hook (§6)
adds the tenant claim its tools need. With §5 and §9, any MCP client can use
it. The client finds the issuer in the protected-resource metadata the SDK
serves and the issuer's metadata under ADR 081's reserved paths, registers
with a client ID metadata document on a login-only issuer (§9), and gets a
token for the MCP server's URI with PKCE and `resource`. MCP's
enterprise-managed authorization builds on token exchange and comes with it
(§11).

### 11. Later

- Token exchange (RFC 8693), first, since delegation and workload identity
  federation ride on it, and MCP's enterprise-managed authorization with them
  (§10). Token exchange is delegation, never impersonation: a token it issues
  for a user names the acting client in `act`, and Zitadel issues none that
  hides its actor (§7).
- Device authorization (RFC 8628) for CLIs and TVs.
- Back-channel logout for third-party clients (first-party ones share the
  session, ADR 081 §12).
- Pushed authorization requests (RFC 9126).
- What the [DPoP amendment](#amendment-2026-12-22-tokens-bound-to-a-clients-key)
  leaves open: server nonces, a client that must use DPoP, an authorization
  code bound to a key.
- The user's roles and permissions in tokens
  ([#425](https://github.com/zitadel/nextgen/issues/425)).
- Credentials as a resource of their own, so a client holds several secrets
  and keys and rotates each without a revision of its application.
- Access to an application for users and teams, as grants on the application
  ([#1283](https://github.com/zitadel/nextgen/issues/1283)).
- An application's status, to deactivate and reactivate it (#1283).
- Team-owned applications, such as a customer's own integration (#1283).

### 12. What a developer touches

Every decision this ADR leaves to a developer has a file in the release, a
command that writes or reads it, and, where the application takes part, an
SDK call or an element; the names below are working names. The CLI describes
each kind in `zitadel resources --json` and chains the commands in
`next_commands` (ADR 064), so an agent finds them where it finds flows and
schemas.

| To | File | Command | SDK or element |
|---|---|---|---|
| Become an issuer | `.zitadel/oauth/oauth.json`, a singleton like branding: the switch (ADR 081 §7), the login-only declaration and the registration switches (§9), scope claim rules (§6) and token defaults | `zitadel settings oauth enable`, or `zitadel application create` when the issuer is off, which says so; `deploy` ships it; `doctor` checks the reserved paths and that a login-only issuer serves only the login | Nothing: the SDK already forwards the paths, and sets a login-only issuer's content security policy |
| Declare an application | `.zitadel/applications/<slug>.json` (§3) | `zitadel application create`, which writes the file and does not deploy, or `setup --sign-in-with` for a relying party (ADR 081 §12); `deploy --dry-run` and `deploy` | A relying party configures its proxy with the issuer and its client id; `auth()` and the session elements are unchanged |
| Register an application | None | `zitadel application create --registered`, or `POST /applications` | The product's own UI calls `POST /applications` through the proxy with the admin's session |
| Protect an API | The `apis` entry of the application's file (§5) | `zitadel application get` reads it; edit the file, then `deploy` | `protectResource({ api })` verifies bearers and serves the API's metadata |
| Add claims from the backend | The hook's URL and policy in the API's entry (§6) | `zitadel application get` reads it; edit the file, then `deploy` | `defineClaimsHook()` in a file the developer owns, served under `/__nextgen` |
| Show and revoke consents | None | None | The connected-apps element (§8) |

## Recommended sequence

1. This ADR, with ADR 081.
2. Applications, declared and registered, with client secrets and the web
   preset, without refresh tokens, with first-party clients only: until
   consent ships (step 5), the server refuses an authorization request from
   a third-party client, and one with `prompt=consent`. The error is
   `unauthorized_client`, with a description that names consent. This
   includes a registered application's clients, third-party by default (§3),
   so #1283's partner integrations wait for step 5. With them come the
   per-project switch and RFC 8414 metadata;
   the authorization endpoint, the token endpoint with `client_secret_basic`
   and `client_secret_post`, and JWKS with EdDSA; the customer-hosted login
   answering authorization requests (ADR 081's step 3); an end-to-end lane
   with an OAuth library, with and without PKCE. `iss` may ship after step 2,
   since adding it later breaks no client; the lane asserts `iss` once it
   ships and, until then, asserts that the metadata does not advertise
   `authorization_response_iss_parameter_supported`
   ([RFC 9207 §3](https://www.rfc-editor.org/rfc/rfc9207#section-3)).
3. OpenID Connect: the ID token with `nonce`, `auth_time` and `sid`;
   `openid-configuration`; RS256; the standard scopes released by `x-claim`;
   userinfo; the conformance suite as an e2e lane.
4. Public clients with required PKCE, refresh tokens with rotation and
   revocation, RP-initiated logout and key rotation.
5. Protected APIs inside applications with `resource`, per-API lifetimes,
   claim rules and the claims hook; consent, its me endpoints and the
   connected-apps element; introspection (RFC 7662) per API, for the clients
   the API names; client ID metadata documents and dynamic registration on a
   login-only issuer; MCP.
6. Service applications: client credentials and `private_key_jwt`; token
   exchange.

From step 3 on, the e2e lane runs the OpenID Foundation's
[conformance suite](https://gitlab.com/openid/conformance-suite) against a
scaffolded issuer, with the OP test plans for what has shipped, since the
protocol spans the server, the SDK proxy and the widget.

## Consequences

### Positive

- Each part has one owner, and customers shape scopes and claims without
  writing protocol code.
- No weak grant from the start leaves nothing to retire later.
- An existing web application with a backend connects from the first release
  (step 2) with any OAuth library.
- An off-the-shelf OpenID Connect library connects from step 3.
- Claims are decided where tokens are signed, so a user cannot forge them.
- The product's own applications travel with the release: a staging project
  gets them from `deploy`, and `deploy --dry-run` shows a redirect URI change
  before it ships.
- A removed application, API, scope or claim rule reaches live grants at
  their next refresh (ADR 081 §10).
- Each decision has one home (§12), so `resources --json`, the scaffolded
  READMEs and the skill can describe it.

### Negative / Risks

- Relying parties on the implicit flow, the hybrid flow
  (`response_type=code id_token`) or the password grant must move to the
  code flow first.
- The claims hook puts the customer's backend on the token path: a slow or
  failing hook fails the tokens of its API, and the sign-ins that need one.
- One shape, two writers: a declared application is read-only in the Console
  and the API, a registered one cannot be edited as a file, and moving a
  registered application into the release is an explicit step (open
  question 6).
- A registered application can hold a slug the developer later wants to
  declare; the release build then refuses the file, and the developer picks
  another slug.
- An access token stays valid until it expires, five minutes by default
  (ADR 037), even after its consent is revoked; from step 5 an API that must
  know sooner has the clients it names introspect (§2), and an API that only
  checks the JWT keeps the gap.
- Client ID metadata documents make the server fetch URLs that clients
  choose; the guards in §9 must hold.
- A client that calls two APIs keeps two access tokens.

## Open questions

1. Whether an application may name a hook for its ID tokens, as an API does
   for its access tokens (§6), or ID tokens and userinfo carry standard and
   rule claims only.
2. Pairwise subject identifiers for third-party clients, so they cannot
   correlate users by `sub`.
3. Which lifetime wins when an application and an API both set one.
4. Which sources besides the user's schema properties claim rules may read:
   teams, the project, the application.
5. Whether the connected-apps component is its own element or part of
   `<zitadel-session>`, and its name.
6. How a registered application moves into the release, since the release
   build refuses a file that takes its slug (§3).
7. Whether a first-hop token, which a client obtains itself with the
   authorization code grant, carries `act` in addition to `client_id`, or
   `act` appears only when a different principal presents the user, through
   token exchange or an operator's act-as (§7).
8. Whether an access token carries the `delegation_id` as a claim, and under
   which name, so that an API outside Zitadel can record the delegation a
   call was made under, or only Zitadel's own records hold it (§7).

## Rejected alternatives

- **A separate `<zitadel-oidc-server>` component for the OIDC pages.** Consent
  would sit on a page the customer builds, which could leave it out, and two
  elements would share one flow's state. One orchestrator keeps consent a step
  no page can drop (ADR 081 §11).
- **Every application a data-plane resource,** as the configuration surface's
  split table has it. The product's own applications would be the one part of
  the product not in its repository: a staging project needs each registered
  again by hand, `deploy --dry-run` cannot warn on a redirect URI change, and
  the identity model and ADR 064 §1 already decide otherwise.
- **A second resource kind for declared applications.** The IdP connection
  shows one document serving both writers; two kinds would need two
  meta-schemas, two listings and a migration between them.
- **Protected APIs as files of their own.** An API would be a second document
  for one application, so two writers could change what it serves, where the
  identity model writes an application with every config it holds in one
  document.
- **PKCE required for confidential clients too,** as OAuth 2.1 has it. A
  confidential client already authenticates at the token endpoint, and an
  existing client on the OAuth 2.0 code flow would need a change to connect.
- **A project-wide claims hook.** A slow backend would fail every sign-in, ID
  tokens for clients that need no custom claim included.
- **Claims decided by a web component.** The user controls the browser.
- **Only rules, or only a hook.** Rules cannot reach data outside Zitadel; a
  hook alone makes every customer run a service for what a rule could add.
- **Implicit, hybrid or password grants for older relying parties.** OAuth 2.1
  drops them: they put tokens in URLs or hand passwords to clients.
- **Several audiences per access token.** Each API could replay a token at the
  others.
- **Open registration on by default, or on an issuer that serves more than
  the login.** Anyone could create clients in a project (ADR 078), and any
  script on a shared origin could consent for one (§9).
- **Calling consents grants.** ADR 032's grants are permissions.

## Non-goals

- SAML and SCIM.
- Roles and permissions in tokens (#425), and organizations inside a project.
- Agent identity beyond token exchange (#375).
- OpenID certification, though the conformance suite runs in an e2e lane
  ([Recommended sequence](#recommended-sequence)), and the FAPI profiles.

## Documentation impact

On acceptance:

- the [glossary](../design/glossary.md): *application* replaces *app* and
  gains its presets and first- and third-party, *client* gets a row, and
  *consent*, *protected API* and *claims hook* get rows;
- the [configuration surface](../design/platform/configuration-surface.md):
  its split table, where the redirect URI and client definition rows become
  declared applications in config and registered applications as data, and
  protected APIs inside applications, `x-claim`, claim rules, the hook and
  the registration switches;
- the [identity surface](../design/cli/identity-surface.md): its app half is
  superseded by the [identity model](../design/api/identity-model.md) (§3),
  and its `role: "server"` question stays open with SAML;
- the [resource map](../design/api/resource-map.md): the application resource
  and the consent me endpoints;
- the [auth flows design](../design/api/authn-and-auth-flows.md): Path 3 gains
  client credentials and the consent step.

On implementation: the API spec, the meta-schema and README for applications
under [`packages/config/defaults/`](../../packages/config/defaults/),
`zitadel resources --json`, the CLI's
[`SKILL.md`](../../apps/cli/skills/zitadel-cli/SKILL.md), the SDK READMEs and
the components README.

## Changes since proposed

Decided on 2026-11-06 and 2026-11-09 in
[#2785](https://github.com/zitadel/nextgen/issues/2785) and
[#2864](https://github.com/zitadel/nextgen/pull/2864), to match the
[identity model](../design/api/identity-model.md), before acceptance:

- App is renamed Application: `/applications`, `zitadel application`,
  `.zitadel/applications/<slug>.json`, the Console and the docs. A client
  stays a client.
- PKCE (§2) is required for public clients and optional for confidential
  ones, where the proposal required it for every client. The review asked to
  keep it required, because making it mandatory later breaks every client
  that started without it. This profile does not make it mandatory for
  confidential clients, so none breaks.
- `iss` on authorization responses (§2) stays required, as the review asked.
  It may ship after step 2, since adding it breaks no client.
- `zitadel application create` writes `.zitadel/oauth/oauth.json` when the issuer
  is off, and `zitadel settings oauth enable` stays for doing that alone
  (§12), under a `settings` group that later protocol switches share.
- A request without `resource` (§5) gets an access token for the client's
  own backend, and for userinfo once OpenID Connect ships, where the proposal
  made it a userinfo-only token.
- The recommended sequence starts with a confidential web application
  through an OAuth server; OpenID Connect, public clients, protected APIs and
  MCP follow, and §2 says what holds until OpenID Connect ships.
- Declared applications (§3) sync mutable by slug, the server keeps an
  immutable revision per edit and the release pins one; the CLI generates a
  new client's `client_id`, which no revision can change.
- A declared client's secret is a project variable the developer sets; a
  registered client's first secret comes from `POST /applications` (§3).
- Application kinds become presets, which are not stored, and clients lose
  `protocol` (§3).
- The party is a field of each client, so a self-registering client never
  inherits first-party from the application it references (§3).
- §3 gains the owner and slug rules: `POST /applications` revises only for
  the owner, the slug is unique across declared and registered applications,
  the release build refuses a file whose slug a registered application
  holds, and a registered application is resolved live, unpinned by any
  release.
- APIs are a config of their application (§5), with no files and no command
  of their own; the scaffold for the claims hook goes (§12).
- §9 says how a self-registering client references an application from a
  record of its own, outside the application's document; introspection per
  API comes in step 5; and §11 gains credentials as a resource, grants on
  applications, an application's status and team-owned applications, with
  token exchange first.
- The risks name the hybrid flow beside the implicit flow and the password
  grant.
- `plan` and `apply` read as `zitadel deploy --dry-run` and `zitadel deploy`.

ADR 081 is amended separately. Its follow-up must change:

- the old app directory and command names in §7 and §12, which read as
  `.zitadel/applications/<slug>.json`, `zitadel application create` and
  `zitadel settings oauth enable`;
- §7's "the §6 documents exist only while it is on", since
  `openid-configuration` answers 404 until step 3 here (§2);
- §7's rule that turning the switch on declares the login application, which
  §12 here does not do yet;
- §12's rule that a registered application whose slug a file later declares
  becomes declared at the next `apply`, and its printed file for a relying
  party registered through the API: §3 here refuses such a file, so §12 must
  say how a registered relying party is moved into the release (open
  question 6) instead;
- its step 3, which bundles PKCE, `iss` and userinfo into "ADR 082's step 2";
- §12's `resource` that defaults to the issuer's own API, which §5 here
  does not define.

ADR 037's introspection note, that introspection needs a stored token or
token id, is amended by step 5 here: the server answers from the JWT and the
consent and revocation state.

## Amendment 2026-12-02: the person chooses the scopes

§8 asked for consent to the scopes as requested, with allow and deny. An MCP
client whose endpoint's challenge names no `scope` asks for every scope in
the protected-resource metadata's `scopes_supported`, which for the platform
API includes `user.delete` and `deployment.write`, and was granted all of
them by one allow.

- **The consent step is a choice.** Each requested scope is offered with
  its group and what it lets the client do: `read`, `change`, `delete`, or
  `offline` for `offline_access`. The consent step renders what the server
  sends, for whichever API the request names.
- **An API's scopes say what they are.** An API's entry in its
  application's document (§5) declares a scope as its name, or as an
  object that adds `access` (`read`, `change` or `delete`) and `group`.
  What a scope leaves out comes from its name, `<group>.<verb>`: the
  `.read` suffix reads, the `.delete` suffix deletes, any other verb
  changes, and the group is the part before the verb. An operation's
  markers, such as `x-zitadel-read-only`, never decide it, since one scope
  can gate operations of both kinds. The declarations land with an
  application's `apis`; until then the server classifies every scope by its
  name.
- **The Zitadel API declares nothing.** Its scopes are the ones its OpenAPI
  spec names, a fixed list that changes only with a server release, and
  they follow the naming rule; a server test fails a scope that does not.
- **Reading starts ticked.** For a client that is not the project's own,
  which is every client the step is shown to, the `read` scopes and
  `offline_access` start ticked, sensitive reads such as users, the audit
  log and variables too, since the closed choice names them; every change
  and delete takes a deliberate tick. This replaces a server-side read-only default: the person, not the
  server, narrows the grant, and a client still learns what it got from the
  token response's `scope` (RFC 6749 §3.3). A grant of no scope at all, a
  request for only `offline_access` with staying connected unticked, has no
  `scope` to name, since the parameter cannot be empty; its missing refresh
  token says what was granted.
- **Staying connected is its own choice.** `offline_access` is shown apart
  from the API's scopes, ticked. Unticked, the client gets no refresh token
  and signs the person in again when its access token expires.
- **Granting nothing is a deny.** An allow names the granted scopes in
  `fields.scopes`. They must be some of the requested ones and, when any
  requested scope is an API's, hold at least one of those; anything else is
  `flow.consent_scopes_invalid` and the step stays. To grant nothing the
  person denies, and the client gets `access_denied`.
- **An allow must name the grant.** When the request asks for any API
  scope, an allow without `fields.scopes` is refused like an empty one: a
  login component that offers no choice must not grant even the reads the
  person never saw as choices. A request for no API scope offers only
  `offline_access`, and an allow that names nothing grants it, as it starts
  ticked.
- **The server's choices win.** The login component puts the step's
  scopes, as the server sent them, into every consent summary a template
  renders, whatever choices the template wrote: a template words and lays
  out the choice, and never decides what is offered or what starts ticked.
- **The choice starts closed, and names what it grants.** The summary
  shows one line of what is granted, "Read only · Stay connected" when
  nothing has changed; under it, the groups the grant reaches, a line per
  access ("View: Users, Audit log", "Edit: Teams", "Delete: Users"), every
  group however many, so the person sees which kinds of data they allow
  without opening the choice; and a button that opens the checkboxes. These
  lines describe the button, so a screen reader hears them before allow.
  Allow and deny follow it in the keyboard order however many scopes are
  asked for, so the refusal stays as near as the yes.
- **The code carries the grant.** The engine checks the choice against the
  request it reads, and the code is issued for the granted scopes in the
  same write that stores it, which checks them against the stored request
  again. A refresh that asks for more stays refused.
- **The words come from the app.** A scope's line is
  `consent.scope.<scope>` and its group's name `consent.group.<group>`,
  resolved by the login component from the dictionaries the app that asks
  for consent passes in `locales`, like every other text of a login hosted
  in the app ([ADR 018](018-widget-owned-locale-resolution.md)). The
  component ships no words for any API's scopes, only for its own controls
  and `offline_access`; a scope or group without words shows itself. The
  console brings the words for the Zitadel API's scopes, as a customer's app
  does for its own, and a server test fails a scope a person's token can
  carry that has no line there. This replaces §5's text keys per scope: the
  key follows from the scope's name.

## Amendment 2026-12-02: remembered consent

**Status:** Proposed.

§8 kept a consent per user, client and API, and §9 asked a client nobody
vouched for on every request, because nothing stored one. A person who
connected an agent was asked the same question each time it signed them in.
Remembering must not turn into granting silently to a client whose identity
nothing assures: a client that holds no secret and returns to a loopback
address can be presented by any program on the person's device, which then
listens on that address. RFC 8252 §8.6 says such a request is not to be
answered without interaction unless the client's identity can be assured.

- **What is remembered.** One consent per person, client and API, the API
  named by the `resource` the request named (empty for a request that names
  none). It holds the person's answer for every scope they were offered,
  granted or declined, the session they answered in, when they last
  answered, and a digest of the client as the server read it:
  its document, for a client that presents one, or its entry in the
  application's document. It is written in the step that issues the code,
  only when the person answered the consent step.
- **The last answer wins, scope by scope.** A scope the step offered takes
  the person's answer to it, yes or no; a scope it did not offer keeps the
  answer remembered. Unticking a scope declines it; asking for less changes
  no answer.
- **Declining a scope takes it back (2026-12-25).** When the person declines
  a scope the consent held as granted, the client's refresh grants for that
  person and its unredeemed codes end with the answer. A grant keeps the
  scopes it was given as long as it is renewed, and the answer is about the
  client, not about one grant. A grant's row records neither its scopes nor
  its API, so every grant of the client ends, as with a revoke: the client goes
  on from the code of the new answer, and the same client on another device
  signs in again. An expired consent, and one given to the client before its
  document changed, still say what was granted: such a consent carries no
  answer over, so what it granted and the new answer does not is taken back
  too. The same holds for a scope the step never starts ticked (one that
  returns a credential, or one that deletes for a client on the person's
  device): allowing the step without ticking it declines it.
- **A client whose identity is assured skips the step** when the person has
  answered for every scope the request names, for that API, granted at
  least one of its API scopes, and the request names no scope that is
  never remembered (below). The skip issues the scopes answered yes, and no
  declined scope. A client that asks for everything the metadata lists, as
  MCP clients do (ADR 092 open question 10), names scopes that are never
  remembered, so it sees the step at every sign-in until the operations
  that return a credential have scopes of their own that such a client
  need not ask for. That is open. Assured means the
  client authenticates at the token endpoint with a secret or key, or its
  answer goes to an `https` URL whose host is not on the person's device.
  A loopback address, `localhost` and its subdomains, the unspecified
  address, a host with a trailing dot, and a host whose last label is
  numeric (which a browser reads as an IPv4 address in any form) all count
  as the device. The
  person signs in and goes straight back to the client; once a live session
  answers a request (ADR 092 §8), nothing is shown at all.
- **Any other client is asked each time, with the last choice ticked.** A
  client that holds no secret and returns to a loopback address, a
  private-use scheme or plain `http` sees the step on every request. The
  scopes it was granted start ticked, except a scope that deletes, which
  starts unticked whatever the person answered before; every other scope
  starts unticked, whatever its access, so a new read is a deliberate tick
  too.
  When none of the granted scopes is an API scope the request asks for, the
  step starts as it would with nothing remembered. The login component
  needs no change: the server marks the lines `selected`.
- **The step is shown again** when the request names a scope the person
  has not answered for (it starts unticked, the others as answered), when
  the client's digest changed since the person answered (the client's
  name, hosts or redirect URIs may have changed: it is then another
  client, and none of the earlier answers ticks its step or carries over
  into the person's new answer), when the request says
  `prompt=consent`, and when the consent is older than 90 days. Skipping the
  step does not renew it: an assured client asks at most once in 90 days.
  The authorization request now keeps its `prompt` for the flow to read, as
  the TODOs of #2795 asked.
- **A declined scope is asked for with `prompt=consent`.** A client that
  needs a scope the person declined starts a new authorization request
  with `prompt=consent`, and the person sees the step with their earlier
  answers ticked as they were. Nothing tells an MCP client to do so yet:
  the API's `403` `auth.scope_insufficient` sends `WWW-Authenticate` with
  `insufficient_scope` and no `scope`, and MCP's step-up authorization
  names no `prompt`. Until both say it, a client on the web keeps the
  scopes it was granted and gets the declined one only from a person who
  signs in with `prompt=consent`. That is open.
- **Some scopes are never remembered, and always show the step.** A scope
  that an operation marked `x-zitadel-returns-secret` names (ADR 094 §5),
  and a scope granted only on the consent step
  (`personal_access_token.create`, ADR 095 §5), is never remembered,
  granted or declined, and never starts ticked. The consent still records
  the answer (2026-12-25), so `listMyConsents` and `auth.consent.granted`
  name everything the client was granted. A request that names one
  shows the step, with the rest ticked as answered: a skip never leaves
  out a scope the request named. A scope granted only on the step shows
  it to a first-party client too. The list is read from the API's document,
  so a new operation that returns a credential, such as creating a
  personal access token (ADR 095, proposed in #3548), joins it by its
  mark. An API of a customer's application declares no marks yet, and none
  of its scopes is held back.
- **A first-party client is unchanged.** It is asked nothing (§3, and the
  platform issuer's `oauth.first_party_clients`); remembering never makes a
  client first-party, nor gives a client a scope it was not granted.
- **A person lists and revokes their consents.** `listMyConsents`
  (`GET /users/me/consents`) and `revokeMyConsent`
  (`DELETE /users/me/consents/{consent_id}`) are a person's own
  (`x-zitadel-self`), in the project they signed in to. The list also takes
  a token issued for the person with `user.read`; revoking takes the session
  cookie only, as ending a session does, so no client revokes another's
  consent. Revoking deletes the consent and ends every
  refresh grant the client holds for that person, whichever API it named,
  since a grant's row does not record its API, and every code it was
  issued for the person and has not redeemed, which would otherwise buy a
  token after the revoke. An access token already
  issued lives out its few minutes (ADR 037). The MCP endpoint offers the
  list as one tool to a person's token with `user.read`, and revoking as
  none.
- **A password set for the person ends their consents.** A password that
  someone else sets for the person (`setUserPassword`) is how they get back
  an account they lost today, so it revokes every consent of theirs, as
  revoking each would, in the same transaction: the clients' refresh
  grants and unredeemed codes end, and each client is asked again. A
  password the person sets at sign-up is not one. A recovery flow that
  lets the person reset their own password must end their consents the
  same way when it is built. An ended session, a deleted client and the
  `session_id` a consent keeps end nothing yet.
- **What a revoke does not end:** the person's session, and a personal
  access token created through the client (ADR 095), which is the person's
  own credential and outlives the client's access by design. Whether
  revoking a consent should also revoke the tokens created under it is an
  open question for ADR 095, which notes that nothing yet records which
  client created one.
- **What a customer gets.** The flow and the storage are shared, so a
  customer's third-party clients are remembered by the same rules, and its
  users list and revoke through the same me operations. The connected-apps
  component of §8 is not built.
- **Before the skip is on for the hosted cloud,** a person must reach
  revoking from the Console. The Console's connected apps now offer it
  (2026-12-25); the skip is still off there.

Open, to decide with the policy work: how long a consent lasts, whether
using it renews it, and whether that becomes a policy setting
([ADR 066](066-operation-policies.md)). Until then it lasts 90 days from
the person's last answer. Likewise what a password set for the person
ends (their consents and the clients' grants here, their personal access
tokens in ADR 095) is to become a setting with that work, since projects
will not all want the same; until then every password set for the person
ends their consents, in every project.

Not decided here: consent events (`consent.given`, `consent.revoked`) and a
consent's `delegation_id` (§7), which wait for the delegation record; and
keying a consent by API rather than by the
identifier the request named, which matters only for an API with two
identifiers, such as the platform's API and its MCP endpoint.

## Amendment 2026-12-03: what ends a grant

**Status:** Proposed.

A refresh grant ended with the session it was given in (§7, §9, ADR 037).
A session lasts 24 hours from its exchange by default and using it does not
extend it, so an agent a person connected stopped working a day later, or
at the person's next sign-out, and the person consented again. That is the
binding OpenID Connect asks for a refresh token issued without
`offline_access`, and the opposite of what it asks for one issued with it:
such a token "normally SHOULD NOT be revoked" when the session is logged out
([Back-Channel Logout §2.7](https://openid.net/specs/openid-connect-backchannel-1_0.html#BCActions)).
Every grant here holds `offline_access`, since only a request granted it
gets a refresh token (§2).

- **A grant outlives the session it was given in.** The session the grant
  names is where the person consented, kept for audit and events; its end,
  expiry or revocation ends nothing of the grant. A grant ends only as the
  next two bullets say.
- **A grant has lifetimes of its own.** It ends when it has not been
  refreshed for 30 days (idle), and 90 days after it was given (absolute),
  whichever comes first. The idle window replaces the 14 days a rotation
  renewed (ADR 037); the absolute one matches how long a consent is
  remembered, so the person answers again on the same cadence. Both become
  settings with the policy work ([ADR 066](066-operation-policies.md)).
- **What ends a grant:**
  - its user is deleted, deactivated or suspended;
  - the person revokes their consent to its client (§8), or chooses to
    revoke every app at once (below);
  - its client presents it to the revocation endpoint
    ([RFC 7009](https://www.rfc-editor.org/rfc/rfc7009)), or an
    administrator revokes the person's grants;
  - a token it replaced longer ago than the grace is presented
    (ADR 037);
  - its idle or absolute lifetime runs out;
  - a password is set for the person by someone else, or by a recovery
    flow, as [remembered consent](#amendment-2026-12-02-remembered-consent)
    already has it: that is how a person takes back an account someone else
    held, who may have consented a client of their own;
  - its client is deleted, or a refresh finds the client no longer
    admitted (§9). The grant is deleted then, rather than refused and kept,
    so a client that returns to the list asks again. A metadata document
    that is gone, broken or cannot be fetched only refuses the refresh: its
    host may have lost it for a moment;
  - the person's answer on the consent step leaves its client without a
    scope they had granted it
    ([remembered consent](#amendment-2026-12-02-remembered-consent)).
- **What ends no grant:** the session ending, expiring or being revoked; the
  person signing out; the person changing their own password; a factor
  added or removed, a passkey, or an identity link. A release revoked, OAuth
  turned off or a scope the API no longer defines still refuse or narrow a
  refresh (§7), and delete nothing.
- **An access token issued from a grant checks the grant.** It names the
  grant it was issued from, and the API checks on every call that the grant
  still exists, is the token's, has not passed its idle or absolute end,
  and that its user is active, as it checked the session before
  ([ADR 092 §8](092-mcp-server.md#8-a-persons-token-on-the-same-endpoint)).
  So every event above stops the agent at its next call, and a deactivated
  user's token is refused at once, which the session check did not do. Its
  `exp` is five minutes from issue, no longer capped by the session's end
  (§7), so a refresh after the session ended still issues a live token. A
  token issued at a code redemption without a grant still checks its
  session, and its `exp` stays capped by it.
- **The person can end every grant at once.** Signing out no longer stops
  an agent, so a person who fears someone got in needs one action that
  does: it ends every grant and unredeemed code issued for the person,
  looked up by the person rather than through their consents, so a
  first-party client that never asked for consent (§3) loses its grant too,
  and it revokes every consent, beside the per-app revoke of the
  connected-apps view. A password a person
  changes for themselves ends nothing, and the change offers this action.
- **The platform's issuer keeps serving its sign-in from the Console's
  origin.** §9 admitted client documents there without a login-only host
  because a grant ended with the session, so a script on that origin that
  approved a client gained nothing it did not hold already. Once a grant
  outlives the session that argument no longer holds, and the origin's
  content security policy carries it instead: the Console's enforced policy
  allows scripts only from its own origin and by the hash of its inline
  ones, with `object-src 'none'`, `base-uri 'self'` and
  `frame-ancestors 'none'`, from the server and from the hosted cloud's
  console service alike, which a test holds equal; the docs and the website
  on the same host enforce theirs by hash too. An injected script therefore
  does not run, and one that runs is first-party code we ship. What remains
  is a flaw in that code, which already holds the person's session and
  everything it reaches, and the hosted cloud's allowance for Vercel's
  toolbar script. A login-only host stays the stronger design, as §9 says,
  and is not a precondition: an application served from one origin, as the
  hosted cloud is, gets the same protection from its policy.

The standards leave the rest to us: RFC 9700 §4.14.2 says a refresh token
SHOULD expire when its client has been inactive, and the server MAY revoke
it on a password change or a logout. Microsoft revokes on a password change
only the tokens obtained with the password, Google only those with mail
scopes, and Auth0 and Okta not unless asked; none ends an offline grant at
sign-out.

Not decided here: whether removing a factor the session signed in with
should end grants obtained with it, as Microsoft does, which needs the grant
to record how its session authenticated; and whether a password set by an
administrator keeps ending grants in every project, which waits for the
same policy work as the consent's lifetime.

## Amendment 2026-12-22: tokens bound to a client's key

§11 left DPoP ([RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)) for later.
A bearer token works for whoever holds it, so one that leaks through a log or
a proxy is good until it expires, and a public client's refresh token has no
client authentication behind it at all. With DPoP a client makes a key pair,
signs a short proof with it for each request, and gets tokens that work only
beside such a proof.

- **The client chooses, by sending a proof.** A token request with a `DPoP`
  header gets bound tokens and `token_type: DPoP`; one without gets bearer
  tokens as before. No project or client setting turns it on, and nothing
  requires it yet: Claude Code, Codex and VS Code send bearer tokens only, as
  checked on 2026-12-21. A broken proof is refused with `invalid_dpop_proof`
  and never answered with a bearer token, so a client cannot lose the binding
  without noticing.
- **Every grant issues them:** the code redemption, the refresh and the
  identity assertion. The access token names the key in `cnf.jkt`, its
  SHA-256 thumbprint ([RFC 7638](https://www.rfc-editor.org/rfc/rfc7638)).
- **An identity assertion may be bound to a key itself.** One whose issuer put
  a `cnf.jkt` in it is taken only with a proof of that key. One bound another
  way, such as to a client's certificate, is refused as `invalid_grant`,
  since this server checks no other method.
- **A public client's refresh token is bound too.** The grant keeps the
  thumbprint, so a refresh needs a proof of the same key, whichever of the
  grant's tokens it presents. One without it is refused, and the grant stays
  for the client that holds the key. A grant that is not bound yet is bound
  from the first rotation with a proof on, and the token that rotation
  replaced is no way around the key. A confidential client authenticates on
  each refresh, so its refresh token is not bound, and it may change its key
  ([RFC 9449 §5](https://www.rfc-editor.org/rfc/rfc9449#section-5)).
- **Revoking needs no proof.** A public client revokes with the token alone
  ([RFC 7009 §2.1](https://www.rfc-editor.org/rfc/rfc7009#section-2.1)), and
  client libraries send no proof there. So whoever copied a bound refresh
  token can end its grant, and not use it.
- **The API and the MCP endpoint check the proof** of a request that sends
  `Authorization: DPoP`, and that its key is the one the token names. The
  scheme and the token must agree: a bound token sent as `Bearer` is refused,
  and so is a token without a key, a secret or a personal access token sent
  as `DPoP`. Such a refusal carries a challenge for each scheme, and the DPoP
  one says what was wrong. The MCP endpoint offers both on every `401`, as
  [MCP's DPoP profile](https://github.com/modelcontextprotocol/ext-auth/blob/main/specification/experimental/dpop.mdx)
  asks, which is still experimental. Bearer comes first, because some clients
  read no other challenge.
- **Checking ships before issuing,** so that no instance, during a deploy,
  meets a bound token it would take for a bearer token.
- **Two algorithms: ES256 and EdDSA,** listed as
  `dpop_signing_alg_values_supported` in the server's and the protected
  resource's metadata. MCP's own SDK signs with ES256 unless told otherwise.
  [RFC 9864](https://www.rfc-editor.org/rfc/rfc9864) names EdDSA with an
  Ed25519 key `Ed25519`, and `oauth4webapi` already sends that name; it is
  accepted, and listed, once the JOSE library this server uses reads it.
- **The URL is the configured one.** A proof names the method and the URL it
  was made for. The server compares the URL with its own configured public
  address and the request's path, never with forwarded headers, which a
  client can write
  ([ADR 081](081-customer-hosted-login-and-oidc-provider.md)). Scheme, host,
  default port and escapes are normalized first; the query is ignored. The
  refusal names the URL the server expected, since a wrong public address in
  the configuration is the likely cause.
- **A proof is good for one minute** before and after the server's time. A
  server setting may allow up to five, the most MCP's profile allows.
- **A proof works once at the token endpoint,** where a second use could
  issue a second token: its `jti` is remembered, as an identity assertion's
  is, until it expires. At the API and the MCP endpoint it is not remembered,
  because that would add a write to every call. There, whoever captures a
  request whole can repeat it for that minute, to the same method and URL
  and with a body of their choice; TLS is what keeps it from being captured.
- **One package checks proofs** (`internal/dpop`), for the token endpoint,
  the API and the MCP endpoint. It may move to `zitadel/oidc`, which has only
  the client's half, once all three use it.

Not decided here:

- **Server nonces** (RFC 9449 §8, §9), which bound a proof's life by the
  server's clock instead of the client's, and cost each client one more
  request when the nonce changes.
- **A client that must use DPoP** (`dpop_bound_access_tokens`), and a project
  or an API that asks it of every client.
- **An authorization code bound to the key** (`dpop_jkt`, RFC 9449 §10). PKCE
  covers a stolen code until then.
- **Who sends proofs of ours:** the SDKs, the CLI, and how a customer's own
  API checks them.

## Amendment 2026-12-30: an application may hold only APIs

**Status:** Proposed, and not built: the application document has no `apis`
yet (step 5 of the [recommended sequence](#recommended-sequence)).
[#1283](https://github.com/zitadel/nextgen/issues/1283) plans a specification
of protected APIs that covers who may call one, so this is accepted only after
its author agrees.

§3 and §5 put an API into the application that serves it, beside the clients
that call it. That suits a product with a website and a backend. It does not
suit somebody who has only an MCP server or a REST API to protect:

- The application document asks for at least one client, so they would create
  one that never asks for a token.
- §5 lets a first-party client call only the APIs of its own application. The
  same company's website, in another application, cannot call this API at all.

**Decision.**

- **An application may hold no client.** `clients` becomes optional, and a
  document that holds nothing at all is refused. The whole file of a lone MCP
  server is its slug, its name and one entry in `apis`. A server that checks a
  token's signature needs no client. One that introspects tokens (§2) has to
  authenticate, so its application holds a client as well.
- **An API can list callers:** clients of other declared applications that may
  ask for its tokens. The clients its own document lists need no mention, and
  third-party clients keep §5's rule: the API is open to them and the person
  consents. Any other client that names the API as its `resource` is refused
  with `invalid_target`.
- **Setup and the console show APIs beside clients.** The first question of
  `zitadel application create`, "What are you connecting first?", also offers
  an API and an MCP server.

**The list of callers** can take any shape that keeps these rules:

- It is on the API's side. §3's "the APIs it may call" means the `apis` of
  the same document, not a second list.
- Only an API of a declared application can list callers. A first-party client
  skips consent (§3), so an API that a customer registered could otherwise
  receive a person's data, through its claims hook (§6), without that person
  being asked.
- It names a caller by its `client_id`, which is never reused (§3), and not by
  a slug, which can become free and go to somebody else. The release build
  refuses an id that no client of the release has, so an application that
  leaves the release leaves no caller behind.
- It applies to every grant type, so also to a client that acts as itself.
- A client taken off the list is refused at its next token request or refresh,
  and its grant for the API ends. That adds one case to
  [what ends a grant](#amendment-2026-12-03-what-ends-a-grant).
- It says who may ask for a token. What the holder may do with it is a matter
  of roles.

`resource` names an API by its identifier. So an identifier is unique in the
project, across declared and registered applications, and the release build
refuses one that a registered application holds, as it does with a slug (§3).

**Rejected: APIs as a resource of their own,** beside applications, as
[Auth0](https://auth0.com/docs/get-started/auth0-overview/set-up-apis), Logto
and Kinde have them. They are easy to find there. But one product would again
be spread over several records, which
[#2785](https://github.com/zitadel/nextgen/issues/2785) moved away from, and
giving a customer access to a product once, as #1283 asks, would have to reach
across them.

**Open:**

- Whether coding agents find their way with this, or better with APIs as a
  resource of their own. Before it is built, agents that know neither try each
  of the two and protect an MCP server with it, as agents built a login for
  [ADR 103](103-sign-in-calls-for-an-app-drawn-login.md). If the separate
  resource wins clearly, the rejection above deserves a second look.
- Whether a caller can be limited to some of the API's scopes, and whether the
  list stays once a client can hold a role on another application
  ([identity model](../design/api/identity-model.md#principals)).
- Whether a person needs access to both applications when a client of one
  calls an API of the other.
- Which identifiers a registered application may claim. One that takes the
  address of the developer's own API could put its claims into tokens for it.
- Whether a third-party client that acts as itself may get a token for an API
  that is open to third parties, since there is nobody to consent.
- How the console shows an application that holds a single client or a single
  API. #1283 asks the same.
