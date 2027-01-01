# ADR 081: The Login Lives in the Customer's App and Becomes Its OIDC Provider

> **Status:** Proposed
> **Date:** 2026-10-24
> **Context:** How the scaffolded login becomes an OpenID Connect and OAuth 2
> provider on the customer's domain.
> **Builds on:** [ADR 057](057-login-customization-categories.md)'s two
> presentation models, in which the customer's app presents every login.
> **Amends if accepted:** [ADR 077](077-api-path-prefix.md)'s reason that
> OIDC endpoints want the server's root, and the documents under
> [Documentation impact](#documentation-impact).
> **Related:** [ADR 021](021-ordered-arrays-for-step-fields-actions-gates.md),
> [ADR 024](024-user-team-lifecycle-ownership.md),
> [ADR 035](035-configuration-environments.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 037](037-token-lifecycle.md),
> [ADR 038](038-user-credential-migration-and-recovery.md),
> [ADR 039](039-signing-key-rotation-and-incident-response.md),
> [ADR 042](042-scaffolded-file-ownership-and-drift-detection.md),
> [ADR 044](044-scaffold-embedding-posture-defaults.md),
> [ADR 065](065-background-jobs.md),
> [ADR 068](068-project-is-the-data-boundary.md),
> [ADR 070](070-cli-auth-method-toggles.md),
> [ADR 073](073-session-cookie-per-project.md),
> [ADR 074](074-preview-releases-on-0x.md),
> [ADR 076](076-error-pages-and-unmatched-routes.md)

## TL;DR

- The customer's app hosts the login at every integration level; Zitadel
  stays a backend API.
- Later, that login becomes the sign-in page of an authorization server whose
  issuer is the app's origin, once the project turns it on in its release.
  Two `/.well-known/` paths reserved now let that happen without the app
  changing.
- Every response that leaves the app passes through the login page, and new
  work adds no credential, protocol or CSRF logic to generated code, so fixes
  ship as version bumps.

## Context

The customer's other apps, third-party apps and MCP clients
([#375](https://github.com/zitadel/nextgen/issues/375)) need a sign-in they
can redirect to. The server has no OIDC endpoint yet, and the widget never
sends the `auth_request_id` that `POST /flows` stores
([`flow.go`](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/apps/api/internal/api/flow.go)). Apps keep generated files and
pinned packages for months, and Next.js reads its generated `matcher` at
build time
([`next/index.ts`](../../apps/cli/src/lib/orca/patchers/rule/next/index.ts)),
so what an authorization server needs from them has to ship first.

## Decision

### Part 1: the login is the customer's

### 1. The customer's app hosts the login

`zitadel setup` scaffolds the login into the customer's app, and at every
integration level the sign-in page is that app's, on its own host or a
branded one, in one of ADR 057's two presentation models:

- **Embedded:** `<zitadel-login>` on pages setup writes and the customer
  owns (ADR 042, ADR 044).
- **Fully custom:** the customer's own UI on the flow API, which takes §8's
  and §9's steps itself to be a sign-in page for other apps.

The Console, Zitadel's own app, signs in the people who administer Zitadel's
resources, with the same widget on the server's origin, into the platform
project
([Console ADR 0004](../../apps/console/docs/adrs/0004-console-deployment-modes.md)
§1). A self-hosted server started by hand without
`platform.bootstrap_project` signs them in to a customer project instead, a
fallback Console ADR 0004 retires.

### 2. One login for many apps

Signing in third-party and legacy apps, one login for all of the customer's
apps, and a branded `auth.acme.com` are Part 2's job: the scaffolded login
app is the OIDC provider on the customer's domain, other apps sign in with it
as relying parties (§12) or as any OIDC client, and `auth.acme.com` is such
an app on that host. `zitadel setup` makes one in a command.

### 3. The integration levels

For the platform overview's deferred
[integration levels](../design/platform/overview.md#integration-levels):

- Levels 3 and 4: their hostnames host the customer's login app. Level 4's
  hostname-to-tenant mapping stays deferred.
- Level 2: an SPA's issuer is its own origin (§5) once its production host
  forwards `/__nextgen` and the reserved paths (§7) and it can sign users in
  there, which waits for ADR 036's publishable key and the public-plane
  exchange ([#560](https://github.com/zitadel/nextgen/issues/560)); until
  then, a login app that has to be an issuer uses a server runtime. An SPA
  whose host cannot forward has no issuer.

### 4. Where a link into the login points

Magic links and email codes (ADR 038), background-job messages (ADR 065) and
invitations (ADR 024) will link to the customer's login. During a browser
request, a link opens the login path the SDK sent (§7) on the request's
origin: the recorded issuer (§5), or else the flow's. Outside one, it opens
the project's link target, one literal primary origin and a login path, set
on the project, not in a release, since these senders resolve no deployment.
The target defaults to the only literal primary pattern and `/login`; a
project with several or none sets it, and until then such a message fails
with an error naming the setting. `setup` writes the target with the login
page, and `doctor` warns when the SDK's `loginPath` (§7) and the target's
path differ.

### Part 2: the scaffolded login becomes the OIDC provider

### 5. The issuer is the app's origin

The issuer is the origin an authorization request reached the app on, as the
server derives it from the forwarded headers; a back-channel request names
it in its path instead (§6). The authorization request records it, and its
code and tokens carry it as `iss` (OpenID Connect Core §3.1.3.7).

Only a loopback origin while developing, or an origin a primary pattern of
the project names, can be an issuer. A project without patterns admits every
origin (ADR 036, 2026-10-08 amendment) but has no other issuer, and the
server's own origin and preview URLs (§10) never are one. A forged
`X-Forwarded-Host` must not mint an issuer, and shared caches never store
origin-dependent answers.

Each project signs with its own keys (ADR 039), published only under its
namespace (§6), so projects that share an origin cannot mint tokens for each
other's clients. Passkeys bind to the issuer's hostname, so the apps behind
one login app share a relying-party ID.

### 6. One namespace on the server

A project's authorization server lives under `/oauth/{project_id}/` on the
server, outside the resource API; the cloud routes it to the server with a
`vercel.json` rule of its own when it ships, as it does the server's other root
paths (ADR 076, amended). Two paths under it are fixed now:
`.well-known/openid-configuration`
([OpenID Connect Discovery](https://openid.net/specs/openid-connect-discovery-1_0.html))
and `.well-known/oauth-authorization-server`
([RFC 8414](https://www.rfc-editor.org/rfc/rfc8414)). The server names the
other endpoints when it builds them, and the metadata lists them in two
places:

- **The browser's,** authorization and end session, under the app's proxy
  path (`/__nextgen/oauth/{project_id}/…`), since they need the issuer's
  cookies and a static rewrite can put the project in a path but cannot add
  a header. Like provider sign-in's callback, this assumes the default
  `/__nextgen` prefix.
- **The back channel,** token, JWKS, userinfo, revocation and registration,
  on the server's public origin (`server.public_base`), under a path that
  names the issuer. A refresh or a service's token request never runs
  through the login app, the server knows the issuer without a forwarded
  header, and a code or refresh token from another issuer fails there. These
  endpoints answer CORS without credentials.

### 7. What the scaffold reserves

From the reservation release on
([Recommended sequence](#recommended-sequence)), every request boundary
forwards `/.well-known/openid-configuration` and
`/.well-known/oauth-authorization-server` to its project's §6 documents,
while the server still answers `404 req.not_found` (ADR 076): a client learns
there is no authorization server at that origin. Without a project id, the
SDK answers the 404 itself.

| Boundary | Change |
|---|---|
| Next.js | Generated `matcher` entries; the SDK maps the paths. |
| Nuxt, SvelteKit, SolidStart, TanStack Start, Qwik Router, Astro, Remix | The SDK alone. |
| SPA dev proxies (Vite, Angular) | Two generated entries, with the project from `ZITADEL_PROJECT_ID`, read as the cookie hooks read it (ADR 073). |
| SPA production hop | The hop `setup` will write ([#560](https://github.com/zitadel/nextgen/issues/560)), with the project id in its destination. |

The SDK proxy sends its `loginPath` (default `/login`) as
`X-Zitadel-Login-Path` on every request it forwards, replacing any incoming
value; without the header, the server uses `/login`. The value must be a
path, so it can only name a page on the issuer.

An app that serves the documents itself takes them out of its boundary. An
older app gets the SDK's part in a version bump and the generated entries
from `doctor --fix`, which `doctor` warns about. Nothing else is reserved.

Reserving the paths makes no app an issuer. A project turns its
authorization server on in the release, with one field of
`.zitadel/oauth.json` (ADR 082 §12) that `zitadel oauth enable` (working
name) writes as ADR 070's commands write theirs: a local edit, live with the
next `apply`, so the repository shows that the app is an issuer and, under
`.zitadel/apps/`, which apps sign in with it. Turning it on declares the
login app itself there (ADR 082 §3). The §6 documents exist only while it is
on; before, the server answers the 404 above, and `doctor` reports an app on
the switch whose boundary lacks the reserved paths. The login-only setup mode
of step 4 in the [Recommended sequence](#recommended-sequence) is the same
switch, on from the start, and declares the issuer login-only (ADR 082 §9).

### 8. How an authorization request reaches the login page

1. The authorization endpoint validates the client and its redirect URI; if
   either fails, it answers the error page (ADR 076) and redirects nowhere.
   It refuses a request whose
   [Fetch Metadata](https://www.w3.org/TR/fetch-metadata/) marks it as
   anything but a top-level navigation, unless it says `prompt=none`, which
   never shows consent, so no script on the issuer's origin can accept a
   consent in the background.
2. It stores the request (`auth_requests` in the
   [auth flows design](../design/api/authn-and-auth-flows.md#oidc-compatibility))
   and redirects (`303`) to the issuer's login path with an opaque handle:
   `/login?auth_request=<handle>`.
3. The handle is not a capability: a cookie set with the redirect binds it to
   the browser, as `_zsso` binds a provider callback, and `POST /flows`
   accepts it only with that binding. Concurrent requests in one browser do
   not end each other, up to a bounded number of bindings: bindings are per
   request, the flow cookie (one `_zflow` per host today) gets one name per
   flow before the authorization server ships, and the proxies pass both
   through unchanged. The bound exists because `client_id` and `redirect_uri`
   are public, so any site can send a browser to the endpoint and every
   binding is sent on every request to the origin; the authorization endpoint
   sets it, and reaching it expires the browser's oldest binding, which ends
   the sign-in that started it.
4. `<zitadel-login>` reads `auth_request` from the page URL and sends it as
   `auth_request_id` on `POST /flows`, also when it restarts a flow; a
   provider round trip returns to the same URL. Generated page code never
   sees it.
5. `login_hint` pre-fills the identifier and maps onto `hint.login_name`,
   whose "auto-submits" description goes: a URL anyone can craft never starts
   an identifier lookup or a message by itself (ADR 078). `prompt=create`
   starts at registration, whatever the page's `purpose`; `prompt=login`, or
   a last authentication older than `max_age`, forces a fresh one;
   `acr_values` stay for step-up.
6. Every response of a flow bound to an authorization request carries the
   requesting app: its id, name, logo, redirect host and party, from the app
   document (ADR 082 §3). The widget puts it in the template context
   (ADR 021) and on `zitadel-flow-step`, so a page can say what the user is
   signing in to, and the engine takes `audience.app_ids` and the app's
   branding (app → team → project) from it, which no widget hint supplies
   today.

Every response that leaves the app goes through the login page. Without
interaction (a live session, `prompt=none`, or a failure after the redirect
URI was validated), `POST /flows` answers a terminal step at once, seeing the
session in the cookie the proxy forwards (ADR 073). End session returns the
same way with its own handle before the widget sends the browser to
`post_logout_redirect_uri`; that handle and its confirmation are decided with
the endpoint. So the SDK proxy never passes a `Location` that leaves the app.

### 9. Completion

- A flow that carries an authorization request ends in a `redirect`,
  whatever its terminal step says, to a `redirect_uri` the server computes:
  the registered redirect URI with `code`, `state` and `iss`
  ([RFC 9207](https://www.rfc-editor.org/rfc/rfc9207)), or an `error`.
  `POST /flows` refuses an `auth_request_id` with a `redirect_uri`.
- The widget exchanges that step's handoff (`POST /sessions/exchange`)
  before navigating, so the session lands on the issuer's origin (ADR 073)
  and signing in for another app signs the user in to the login app too. The
  code is bound to that session; a step without a handoff navigates at once.
- Flows without an authorization request are unchanged.

This amends the auth flows design's rule that the OIDC adapter consumes the
handoff, which would leave no session on the issuer, and no SSO.

### 10. Which deployment serves an authorization request

A request is served from the newest deployment to its `Origin` (ADR 068,
[#536](https://github.com/zitadel/nextgen/issues/536)), which a flow seals at
its first step. `/authorize` has no `Origin`, and a token request carries the
client's origin or none, so:

- The authorization endpoint resolves the newest deployment to the origin it
  reached (§5), where a declared app and its redirect URIs live (ADR 082
  §3); a registered app is data and needs none.
- The flow an `auth_request_id` opens must run on the recorded issuer's
  origin (§5), and seals the deployment the request resolved there, so the
  request and the flow read one release.
- The code carries that deployment to the token endpoint, which never
  resolves from an `Origin` or falls back to the project default target
  ([#1616](https://github.com/zitadel/nextgen/issues/1616)). A refresh and
  userinfo resolve the newest deployment to the token's issuer instead and
  never widen the grant: an app or an API gone from it fails the request, a
  scope gone from it drops out of the token, and no refresh adds one
  ([RFC 6749](https://www.rfc-editor.org/rfc/rfc6749) §6). So removing an
  app, an API, a scope or a claim rule reaches live grants at their next
  refresh. A revoked release ends its flows and codes.
- A preview URL ([#1312](https://github.com/zitadel/nextgen/issues/1312))
  signs users in but is never an issuer, so OIDC changes are tested on
  loopback or a primary origin kept for staging.
- In relying-party mode (§12) the login app's flow decides, even when the two
  apps pin different releases
  ([#1635](https://github.com/zitadel/nextgen/issues/1635)): a relying
  party's `X-Zitadel-Release` does not apply to the protocol endpoints.

### 11. Consent and account choice are flow steps

The engine inserts both; page code and flow definitions cannot add, drop or
reorder them, so a flow edit cannot remove a third-party client's consent
screen. On the wire they are ordinary steps with reserved names,
`account_choice` and `consent`, which the flow-definition meta-schema lists
as reserved and the validator refuses, as it refuses the engine-injected
`back` action
([`flow_definition_validator.go`](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/apps/api/internal/domain/flow_definition_validator.go)).
Their payload is documented with the step: the app's name, logo and redirect
host (§8), the requested scopes with their text keys (ADR 082 §5), the
accounts to choose from, and accept and deny actions. A widget template or a
`zitadel-flow-step` listener sees them like any step; a fully custom UI (§1)
renders them itself, and the engine completes no request whose step it
skipped.

Account choice comes first, on `prompt=select_account`, or whenever a live
session exists if the app's document asks for it; signing in as someone else
replaces the session at the exchange. Consent comes last, when the app
requires it for scopes not yet granted, on every request if its document
says so, or when the request says `prompt=consent`. Consents are kept per
user, app and scope. A first-party app (ADR 082 §3) needs no consent unless
the request asks for it. The widget renders both from the step payload in a
widget release; a request that needs a step the calling widget predates (§13)
fails with an error to the client.

A team's own sign-in providers reach the identifier step the same way: the
engine adds the connections of the team a request resolves (`hint.team_id`,
which already selects the flow definition) to a step that names them by
source rather than by slug. The team-scoped connection and the step's source
field are decided with the [IdP design](../design/idp/README.md); the
mechanism is this one.

### 12. Relying-party mode

`zitadel setup` gets a mode, working name `--sign-in-with <issuer>`, for an
app with a server runtime that signs in with another app. It gets the
request boundary and server SDK, configured with the issuer and a client id,
instead of a login page.

- The SDK sends protected routes to the issuer's authorization endpoint from
  its metadata, with PKCE, `state`, `nonce` and a `resource` that defaults to
  the issuer's own API when it declares one (ADR 082 §5), and answers the
  callback and sign-out under `/__nextgen`, reserving no root path.
- The CLI declares the app as a first-party web app of the issuer's project
  (ADR 082 §3), with redirect URIs on its origins, so its users are that
  project's. Inside the issuer's repository it writes
  `.zitadel/apps/<slug>.json`; elsewhere it registers the app through the API
  and prints the file, and a registered app whose slug a file later declares
  becomes declared at the next `apply`. The discovery document's endpoint
  paths name the issuer's project (§6). Signing in with another project is an
  IdP connection, out of scope.
- The app is a confidential client with its own credential,
  `private_key_jwt` or a client secret its file references, never the
  project secret.
- Its session is a Zitadel session, not one the SDK keeps for itself. The
  token response to a first-party app of the same project carries a handoff
  beside the tokens. The SDK validates the ID token as OpenID Connect Core
  §3.1.3.7 requires (its signature against the issuer's JWKS, `iss`, an `aud`
  that names the client, `nonce`), then exchanges the handoff at
  `POST /sessions/exchange` with its client credential in place of the
  project secret, an amendment to ADR 036, and the project cookie lands on
  the app's origin (ADR 073). `auth()`, the session elements and
  `<zitadel-logout>` work unchanged, revocation is immediate (ADR 037), a
  sign-out at either app ends the session they share, and no token becomes
  script-readable. An access token is for the resources it names; where the
  app accepts one as a bearer, ADR 036's rule applies.

SPAs, with no server for the callback or the cookie, are not covered yet
(open question 7).

### 13. What generated code never owns

Generated code owns route files, the page around the widget (ADR 042),
configuration values and the path list a framework reads statically. New
work never gives it:

- **credentials:** the project secret, client credentials, and session,
  handoff and OAuth tokens. The SDK reads secrets from the environment and
  attaches them only where ADR 036 allows;
- **protocol handling:** endpoints, metadata, redirect-URI validation, PKCE,
  `state` and `nonce`, the code exchange, token validation and logout;
- **CSRF and cookie policy:** `X-Zitadel-CSRF`, origin checks, cookie
  attributes and ADR 073's cookie names;
- **flow logic:** steps, consent and account choice, §8's handle and §9's
  completion rule.

Two places predate the rule. The generated SPA dev proxies attach the project
secret, which ADR 036's publishable key retires, and carry ADR 073's cookie
hooks, which ADR 073 expects to move into a helper with it; the generated
SvelteKit hook hands the secret to its SDK. This ADR adds only path entries
to generated files.

So fixes ship as package releases and reach apps as version bumps, with
`doctor --fix` migrating a generated file it recognizes. Pins stay exact
(ADR 074 §4); a fix reaches pinned apps through `doctor`'s
[`dependency-version`](../../apps/cli/src/cli/commands/doctor/checks/dependency-version.ts)
check, security advisories, and the server. The SDK proxy and the widget
name their package and version on every request (`X-Zitadel-Client`); the
server records them on the request's event and answers a version below a
published security floor with a warning header, which the SDK logs as an
error and `doctor` reports, without refusing the client.

### 14. What the server can turn on alone

For an app on the reservation release or later, turning the project's
authorization server on (§7) authorizes clients at the app's origin without
the app changing; an SPA needs #560 first (§3). What builds on that arrives
in package releases, never in a re-scaffold: consent, account choice and end
session (§8, §11), relying-party mode (§12), and the SDK accepting the
authorization server's access tokens as bearers, which its verifier cannot
yet: it expects `iss` to be `ZITADEL_URL` and fetches keys from
`{ZITADEL_URL}/auth/keys`
([`jwt.ts`](../../packages/sdk-core/src/jwt.ts)).

### 15. ADR 077 loses one reason

ADR 077 moves the resource API under `/api/v1/` partly to give protocol
endpoints the server's root. For OIDC that no longer holds: the metadata sits
at the app's root, and the server needs only `/oauth/`. If both ADRs are
accepted, ADR 077's §2 lists `/oauth/` where it lists
`/.well-known/openid-configuration`, and a cloud that routes the server by
prefix routes `/oauth/` beside `/api/`.

## Recommended sequence

1. This ADR and the documents below.
2. The reservation release, before the server's OIDC: the SDK's mapping and
   `X-Zitadel-Login-Path`, the `matcher` and dev proxy entries and their
   `doctor` migration, the widget's handle and completion rule, and
   `X-Zitadel-Client`.
3. The authorization server (ADR 082's step 2): the switch and its file
   (§7), stored requests, a flow cookie per flow, per-project signing keys,
   the authorization code flow with PKCE and `iss`, codes that carry their
   deployment and refreshes that resolve the newest, metadata, and JWKS,
   token and userinfo on the server's origin.
4. The self-host path: a login-only setup mode, Nuxt first, and a compose
   example that runs that app on its own hostname beside the server
   ([compose quick start](../quick-start/docker-compose.md)).
5. Consent, account choice and end session, as reserved steps with the app on
   every response (§8, §11), with their widget release.
6. Relying-party mode, with the handoff on the token response (§12).

The link target (§4) ships with the first message that links to the login
from outside a browser request.

## Consequences

### Positive

- No app is scaffolded again for OIDC (§14), and an app gives up only two
  root paths, under the `/.well-known/` prefix
  [RFC 8615](https://www.rfc-editor.org/rfc/rfc8615) reserves.
- Relying parties, and MCP clients once a resource names the issuer, find the
  authorization server at the app's origin, and the apps behind one login app
  share a passkey relying-party ID.
- The repository shows that an app is an issuer and which apps sign in with
  it (§7, ADR 082 §3), and a relying party keeps one session with the login
  app (§12).

### Negative / Risks

- `/__nextgen` becomes part of public endpoint URLs, so renaming it breaks
  clients that copied them.
- The back channel names the server's host (§6): a relying party that
  copies the token URL instead of reading the metadata breaks when the
  customer leaves the cloud, and a self-hosted server must be reachable by
  relying parties (open question 9).
- Moving the login app to another domain changes the issuer, which relying
  parties pin, and the passkeys' relying-party ID;
  [ADR 038](038-user-credential-migration-and-recovery.md)'s related origins
  help with the latter.
- The login app becomes availability-critical for every sign-in, though not
  for refreshes and service tokens (§6). The Console does not depend on it
  (§1), but under §1's fallback, restricting the customer project's origins
  to the app's locks operators out of the Console after the first step
  ([#2297](https://github.com/zitadel/nextgen/pull/2297)).
- Every script on the issuer's origin acts with the user's session: it can
  start an authorization request with its own PKCE verifier, drive the flow
  and redeem the code for any public client, and with open registration for
  a client it brings. §8 keeps it from accepting a consent in the
  background, and open registration needs a login-only issuer (ADR 082 §9);
  an issuer that serves a whole app trusts every script that app loads.
- Silent SSO costs one load of the login page (§8). `prompt=none` in an
  iframe works only for clients on the issuer's site, since a cross-site
  frame gets neither the session nor the flow cookie; others use refresh
  tokens.
- An app under a base path, or on a host it shares, cannot be an issuer: the
  metadata has to sit at the host's root.
- A dedicated sign-in host such as `auth.acme.com` is one more app the
  customer deploys and runs (step 4 helps self-hosters).
- Apps pinned before the reservation release need a version bump, and
  Next.js apps a `doctor --fix`, before they can be an issuer.

## Open questions

1. Is `/__nextgen` the public name, or does it change before OIDC ships?
2. The relying-party flag's name.
3. Whether `POST /flows`'s free-form `redirect_uri` goes once authorization
   requests exist; they already carry the allowlist its TODO asks for.
4. Whether the server refuses clients below the security floor after GA.
5. Whether the SDK serves [RFC 9728](https://www.rfc-editor.org/rfc/rfc9728)
   protected-resource metadata for an app that hosts an MCP server. It names
   the app's own resource, so it belongs to a resource-server feature, not to
   this reservation.
6. Whether an SPA needs ADR 036's minimal worker on platforms that do not
   forward the original host.
7. An SPA as a relying party: a public client that holds its tokens in the
   browser, under the OAuth guidance for browser-based apps, or a backend
   that holds them for it.
8. Can the passkey relying-party ID be the registrable domain rather than
   the full hostname (`passkeyRPFromOrigin`), so moving the login between
   subdomains keeps passkeys? ADR 038's related origins are the other lever.
9. Whether a project may keep its back channel under the app (§6), for a
   server only its operators reach or a customer who wants no Zitadel host
   in its metadata.

## Rejected alternatives

- **Zitadel renders the login on a custom domain** (Level 3's model): a
  second owner of the sign-in page, when a login app on that host does the
  same jobs (§2).
- **A prebuilt SPA login for self-hosters and homelabs:** it needs OIDC, as a
  static bundle the publishable key (#560), and a hostname of its own, since
  on the server's origin it cannot sign anyone in
  ([#2297](https://github.com/zitadel/nextgen/pull/2297)); and it would run
  the last deployment to its origin (#536). Then it is this ADR's login app,
  prebuilt, and a second owner of the sign-in page that customers fork, as
  with Zitadel v4's Login V2. Homelabs have Zitadel v4; self-hosters get
  step 4 of the [Recommended sequence](#recommended-sequence).
- **Scaffold the OIDC routes on demand** (the configuration surface's plan):
  a re-scaffold by another name.
- **Endpoints at the app's root:** each is a common route name that would
  need a `matcher` entry.
- **Create the flow at `/authorize` and redirect with `?flow=`:** the flow
  loses the page's `purpose` and definition, flow creation becomes a
  cross-site `GET`, and a restart drops the request.
- **Generated page code reads the handle:** the same lines in every
  template, and a page that forgets them drops the request.
- **Let the proxy pass redirects that leave the app:** every app on that SDK
  would accept answers that send its browser anywhere.
- **A server-rendered page that redirects:** a page Zitadel renders in the
  sign-in path on the customer's origin, which belongs to the app (§1).
- **Serve the widget from the server:** each server deploy would change it
  under every app, so pins would mean nothing.
- **The issuer on Zitadel's host,** such as `zitadel.cloud/p/<project>`:
  tokens and passkeys tied to Zitadel's domain break when the customer
  leaves the cloud.
- **Every endpoint under the app:** every refresh and service token would
  depend on the login app's availability and, on serverless hosts, bill an
  invocation of it, and DPoP would rebuild `htu` from forwarded headers.
  Discovery fixes only the issuer, and Google's endpoints sit on hosts other
  than `accounts.google.com` too.

## Non-goals

- SAML and SCIM.
- Token formats, claims and lifetimes (ADR 037), the ID token included, and
  the app document beyond what §12 needs (ADR 082 §3).
- What else MCP clients need: protected-resource metadata
  ([RFC 9728](https://www.rfc-editor.org/rfc/rfc9728)), client registration
  and resource indicators ([RFC 8707](https://www.rfc-editor.org/rfc/rfc8707)).
- Logout propagation to third-party relying parties (ADR 082 §11).
- Level 2's cookie subdomain and Level 4's hostname mapping.

## Documentation impact

This change corrects the overview's pointer to ADR 057's presentation models.
On acceptance:

- the platform [overview](../design/platform/overview.md) and
  [README](../design/platform/README.md): Level 1's "scaffolded later"
  paragraph, Level 2's endpoints and issuer, and Levels 3 and 4;
- [`configuration-surface.md`](../design/platform/configuration-surface.md):
  §6 and §7 replace "Proxy endpoints (scaffolded on demand)", §5 and §4
  what it says about `iss` and magic-link hostnames, and ADR 082 its split
  table's app rows;
- [`resource-map.md`](../design/api/resource-map.md#hosted-protocol-surfaces)'s
  hosted protocol surfaces, and
  [`authn-and-auth-flows.md`](../design/api/authn-and-auth-flows.md)'s OIDC
  compatibility lock and Path 3;
- the [glossary](../design/glossary.md)'s *custom domain* and *project* rows
  and integration levels;
- ADR 077's README summary, if both ADRs are accepted.

On implementation: the CLI's
[`SKILL.md`](../../apps/cli/skills/zitadel-cli/SKILL.md), the SDK and
components READMEs, the API spec's `hint.login_name` description, and the
[compose quick start](../quick-start/docker-compose.md).

## Amendment (2026-10-31): §10, no project default target

There is no project default target: a caller with no `Origin` is served the
project's newest primary deployment
([ADR 085](085-which-release-serves-a-request.md)). The rest of §10 stands: the
code carries the deployment for an authorization code grant, and a refresh and
userinfo resolve the newest deployment to the token's issuer.

## Amendment (2026-11-25): §5–§7, the issuer's path and the switch's file

The issuer carries the project in its path rather than being the bare origin:
a project's issuer is `{origin}{prefix}/oauth/{project_id}`, the origin being
the one §5 admits and the prefix empty, or `/__nextgen` when the request came
through the app's proxy (`X-Forwarded-Prefix`, §6); the platform's own issuer
is `{public_base}/oauth` on the server's public origin.
The §6 namespace and the two reserved `/.well-known/` paths of §7 stand.

The switch of §7 is the one file `.zitadel/oauth/oauth.json`, a directory kind
holding at most one descriptor like `.zitadel/branding/`, which
`zitadel settings oauth enable` (the working name `zitadel oauth enable` is
retired; [ADR 082 §12](082-oauth-and-oidc-server.md)) writes as a local edit:
`zitadel deploy` ships it as the release's `oauth` resource, and a release
without it leaves the authorization server off.

## Amendment (2026-12-02): §8, a request's lifetime and a POST from another site

A request stays open 15 minutes from the authorization endpoint's redirect,
an authentication attempt's lifetime, however long its flow takes. The flow
cookie is renewed on every step and the request is not, so a sign-in still
going at minute 15 fails on the step that would answer the request, with
`flow.auth_request_invalid`, and the client starts again. Sliding the request
along with its flow would cost a write on every step; a longer fixed window
would keep a handle open that nobody uses.

A browser sends no `SameSite=Lax` cookie with another site's `POST`, so the
bound of §8.3 could not count the bindings it holds. The authorization
endpoint answers such a `POST`, or one whose browser does not say where it
came from (`Sec-Fetch-Site`), with a `303` to the same request as a `GET`,
which sends them. A `POST` from the issuer's own site goes on as it is.

## Amendment (2026-12-02): §8.3, a cookie per flow

Each flow has a cookie of its own, `_zflow_{flow_id}`, so two sign-ins in one
browser no longer end each other. The cookie follows the flow's `id`: a
response whose `id` changed, after a pivot or a pop, sets the new cookie and
deletes the old one. A sealed flow state is a few KB, and a browser sends
every flow cookie with every request to the host, so a browser keeps at most
three: starting a flow deletes the oldest the request carried beyond that,
which ends those flows. The name depends on the request, so the cookie is no
parameter of the spec; `x-zitadel-cookie` names it on the operations that
read it.

## Amendment (2026-12-02): §8.5, what a request asks of the sign-in

The authorization endpoint stores a request's `prompt` values, its
`max_age` (`prompt=login` arrives as 0) and its `login_hint`, and ignores a
`prompt` value it does not know and a hint it cannot store. `POST /flows`
admits the request before it resolves a definition, so:

- `prompt=create` resolves the project's registration; a project without one
  signs the user in as the page's `purpose` says, rather than failing.
- The request's `login_hint` takes the place of the page's
  `hint.login_name`: the client knows who signs in, the page's markup does
  not. Either only pre-fills the identifier field.
- A first-party client whose request says `prompt=consent` gets the consent
  step (§11) in place of a refusal.

`POST /flows` reads the session cookie the proxy forwards (ADR 073). A
session of the project answers a sign-in (a flow of purpose `login`) at
once when its client needs no consent, or the person already gave it for
every scope the request asks (ADR 082, amendment of 2026-12-02): the
flow's first step is the terminal `redirect` with the code, for the scopes
granted, bound to that session, and no handoff. The session must be active,
and signed in to an active user who last proved a credential within
`max_age`. The user must also be one the flow's definition would sign in,
of its user schema, and the one `login_hint` names, when the request names
one: a session never skips who a sign-in admits. Otherwise:

- A page that starts any other purpose (`register`, `reauth`) gets that
  flow's step: a session never answers for a registration or a fresh
  proof.
- A client that holds no secret and is answered at a loopback address or
  a custom scheme signs the person in: any program on the device can
  present it and listen there, so its identity is not assured (RFC 8252
  §8.6). No such client is the project's own yet; the rule waits for
  public application clients (ADR 082).
- `prompt=login` (a `max_age` of 0, which no clock skew meets) and
  `prompt=select_account` sign the person in, until account choice is a step
  (§11). `prompt=create` registers a new account.
- A client that still needs consent signs the person in again before the
  consent step: showing consent alone on a live session waits for the step to
  stand without a sign-in in front of it.
- `prompt=none` is refused at the client's redirect URI with
  `login_required`, or `consent_required` when the client needs consent
  (OpenID Connect Core §3.1.2.6). The refusal spends the request, as a
  denial does: it expires, so a reload of the login page after the person
  signed in elsewhere sends no code for a `state` the client heard
  refused. A `prompt=none` request no definition resolves for gets
  `login_required` too, rather than an error the client never sees.

Not yet: the factors a definition asks for beyond its user schema. The
engine evaluates no factor requirement or `acr_values` yet, so a session
from a password sign-in answers a definition whose sign-in wants a passkey.
That check comes with step-up.

A flow that ends as it starts runs against no session of its own, so a
client that renews silently leaves no anonymous session behind: the engine
answers or refuses before the service creates one for a sign-in.

## Amendment (2026-12-02): §8.6, the client on every response

The flow carries the requesting client, not an app: a client that presents
its metadata document belongs to no application of the project. `POST /flows`
reads the client when it admits the request, and the flow state keeps it as
it stood then, so every response, `client`, names the same one: its
`client_id`, its `application_id` when it has one, its name, the host of its
redirect URI, the host of its document for one nobody registered, and
`first_party`. A client that is gone by then refuses the request as an
unknown one would.

The request's application replaces the page's `hint.app_id` when the
definition is resolved, and a client of no application hints none. Not yet:

- A logo: an application document has none to carry.
- The app's branding: branding is the release's, with no app or team level
  to resolve.
- The widget's template context and `zitadel-flow-step`: a change to the
  SDKs' event contract, made on its own.

## Amendment (2026-12-21): §8.5, a session answers only when it meets the authentication policy

Before the server issues an authorization code for a session without a
sign-in, it compares the checks of the session with the `authentication`
policy of the serving release
([ADR 097 §4.1](097-authentication-requirements.md#41-sign-in-and-session-reuse)).

- The checks meet the policy: the user does not sign in again. The server
  redirects the browser to the redirect URI of the client, with the
  authorization code in the `code` parameter.
- The checks do not meet the policy: the server issues no authorization
  code. The login page shows the sign-in step, as for a browser without a
  session. A `prompt=none` request gets `login_required`
  ([ADR 097 §4.2](097-authentication-requirements.md#42-step-up-and-reauthentication-sensitive-actions)).
  The server does not end the session.

This replaces one statement of the amendment of 2026-12-02 to §8.5: a session
from a password sign-in no longer answers under a policy that sets
`mfa_enforced`. Still not evaluated: the factors a definition asks for beyond
its user schema, and `acr_values`.

## Amendment (2026-12-24): a sign-in answers a request, not a flow

Stored login flows are retired
([ADR 104 §10](104-sign-in-calls-from-a-browser.md#10-stored-flows-end)), so
`createSignIn` and `createSignUp` take the `auth_request_id`
([ADR 104 §5](104-sign-in-calls-from-a-browser.md#5-another-apps-sign-in-request)).
What this ADR decides about a request, its client, consent and a live session
still holds. Three things read differently:

- **§8.3, the cookie:** each sign-in has a cookie of its own,
  `__Host-_zsignin_{attempt_id}`, at most three per browser. The amendment of
  2026-12-02 describes `_zflow_{flow_id}`, which is gone with
  `x-zitadel-cookie`.
- **§8.6 and §11:** `requested_by` names the client on every answer, and
  consent is the `consent` action. A page that cannot draw it is refused, so it
  cannot be skipped. `<zitadel-login>` still shows consent as a step to its
  templates and in `zitadel-login-step`, formerly `zitadel-flow-step`.
- **§8.5:** `purpose` and the definition no longer choose who may sign in. The
  user schemas the release pins do. A request that ran out fails with
  `sign_in.auth_request_invalid`, formerly `flow.auth_request_invalid`.

## Amendment (2026-12-24): §4, the project's link target

The link target is the `link_target` field of a project: one URL, which is
a primary origin of the project followed by a path. The requests, the
project read, `project.created` and `project.updated` all have the link
target as this one URL. `createProject` and `updateProject` set the link
target, and `null` on `updateProject` removes it. The server accepts a
URL only when its origin is a primary origin of the project, and its path
starts with a single `/` and has no query and no fragment. On
`createProject` the primary origins of the project are the primary origins
in the same request.

A project has no default link target, which replaces the default of §4. The
server cannot check that the app serves the path of a link target. A
default of `/login` on the only primary origin would therefore give an app
with another `loginPath` (§7) links that open no login page, and the server
would report no error. A message that needs the link target fails until the
link target is set, with the error of §4 that identifies the setting.

A project read returns the link target, or `null` when no link target is
set.

The server refuses to remove a primary origin that the link target uses,
with `409` and `origin.used_by_link_target`, because the link target would
otherwise point to an origin the project no longer has. The admin sets the
link target to another primary origin or removes the link target, and then
removes the origin.

The platform project cannot have a link target. The server replaces the
primary origin of the platform project when its public base changes, and a
link target would block the replacement when the server starts.

`project.created` records the link target in `link_target` when the
request sent one. `project.updated` records a change of the link target in
`link_target`: the URL of the link target, or the empty string when the
link target was removed. The payload of both events has no `link_target`
key when the request did not send `link_target`.

`zitadel project create --link-target` sets the link target when it creates
the project. `zitadel project update` sets and removes the link target, and
`zitadel project get` displays the link target. The CLI runs
`project update` as the signed-in person and not with the project secret of
a folder.

The CLI no longer has `zitadel setup`, and `zitadel doctor` no longer checks
the app, so the sentence of §4 on `setup` and `doctor` no longer applies.
The rest of §4 stands.
