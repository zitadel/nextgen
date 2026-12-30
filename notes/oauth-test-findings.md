# OAuth server, apps and login: test findings

Found 2026-12-03 and 2026-12-04 while testing #1425 against a local server
built from `test/oauth-e2e` (merged with `main` at `ac797802b`). The client
side used `oauth4webapi`, `openid-client` v6, Go `golang.org/x/oauth2` and raw
requests. The resource server side used `jose`. The scripts are in the
session scratchpad, not in the repo.

An earlier round ran on a server binary built before #3629 and #3640. Its
results on sign-out, `/revoke` and password set no longer hold and are left
out here.

## Bugs

### An evicted sign-in tab dead-ends

A browser keeps at most three `_zflow_*` cookies. Start a fourth sign-in
(four tabs or apps) and the oldest tab's cookie is pushed out. Submitting the
email there shows the raw text "flow cookie is missing or invalid", with no
way forward. A reload recovers. The answer is a 401, and `<zitadel-login>`
restarts the flow only on 404 and 410.

### Loopback redirect URIs do not match on any port

The `redirect_uris` description in
`apps/api/api/openapi/endpoints/schemas/application-client.yaml` says a
loopback URI "matches on any port (RFC 8252 §7.3)". Only a public client gets
that (`apps/api/internal/oauth/client.go`, `ApplicationType`), and an
application client can only be `confidential`. With `http://127.0.0.1/callback`
registered:

- `http://127.0.0.1:5555/callback`, `http://127.0.0.1:4000/callback` and
  `http://[::1]:6000/callback` are refused with "The requested redirect_uri
  is missing in the client configuration".
- The portless URI is accepted at registration but matches only port 80.

Either the description or the matching is wrong.

### `deploy` drops the reason an application is invalid

A declared client with `http://shop.example.com/callback` passes
`deploy --dry-run`. `deploy` then fails with "release: invalid application
shop-web: application: invalid." The server's details name the setting
(`/clients/0/redirect_uris/0: an http redirect URI must be on a loopback
host`), but the CLI message leaves it out. #1425 asks that an invalid value
is refused with an error naming the setting.

### The login page can be framed

The starter app's `/login` sends no `frame-ancestors` or `X-Frame-Options`;
the server's own responses do. A cross-site page gets nothing, because the
SameSite cookies are not sent. A same-site page (a sibling subdomain) gets a
working sign-in form in its frame. RFC 9700 §4.16 says the page must not be
frameable. The SDK middleware could set the header on the login route.

### `zitadel start` serves no OAuth server

The local server starts without `oauth.enabled`, and the CLI does not set
`NEXTGEN_OAUTH_ENABLED`. `settings oauth enable` and `deploy` both report ok,
while the issuer and its metadata answer 404. The hosted cloud turns it on in
its launcher; the journey now sets it in `run-local.mjs`.

## Gaps

- **Access tokens carry no `scope` claim**, even when the token response says
  `scope=offline_access`. RFC 9068 §2.2.3 says it should. Minor, since
  `offline_access` means nothing to a resource server.
- **`application create --preset web` declares no `refresh_token` grant.** A
  backend asking for `offline_access` gets no refresh token and no error.
  The guide (`connect-website-backend.mdx`) does not mention it.
- **A project's own API cannot be a token's audience.** On a project issuer
  `resource` always answers `invalid_target` (`definedScopes` in
  `apps/api/internal/oauth/authorize.go`); only the platform issuer serves an
  API. An API must accept tokens whose `aud` is the calling client. Planned
  in ADR 082.
- **An admin password set keeps the session.** It now ends refresh grants,
  as ADR 082's 2026-12-03 amendment says, but the browser still signs in
  silently. ADR 037 lists a password reset as ending sessions.
- **`application list` keeps a dropped declared app.** After its file is
  removed and deployed it still shows `declared: true`, with nothing saying
  no live release serves it. Its client is correctly refused.
- **Small error pages instead of redirects:** `max_age=-1`, `max_age=abc`
  and `HEAD` on authorize get a 400 page instead of an error redirect;
  `prompt=bogus` is ignored.

## Docs out of date

- ADR 095's table row "What a password set ends" says OAuth grants are not
  ended; they now are.
- ADR 095 still says "the server answers none from a live session alone",
  which #3568 changed.

## Design questions

- `state` is required even with PKCE (`checkAuthRequest` in
  `apps/api/internal/oauth/authorize.go`). OAuth 2.1 makes it optional then;
  the reason is in a code comment, not the ADR.
- `redirect_uri` is required even when the client registers only one.
- Registering an existing email says "An account with these details already
  exists", which tells anyone which emails have accounts.
- Denying consent ends the session, so the next sign-in asks for the
  password again.

## Checked and working

- **Client libraries:** `openid-client` v6 (RFC 8414 discovery, the RFC 9207
  `iss` check, PKCE, refresh, revocation) and `x/oauth2` (header, params and
  auto-detect, `TokenSource` refresh with rotation) work for a third-party
  client, a declared client and the client ID `my.app~x@corp` with the secret
  `p@ss:w0rd+/=%&é~x`, over Basic and form-post.
- **Authorization endpoint:** `iss` on success and error callbacks; exact
  redirect matching (port, host case, query, trailing slash); plain PKCE,
  `fragment` and `form_post`, request objects, duplicate parameters and a
  `state` over 2048 bytes refused; unknown scopes ignored without
  `resource`, `invalid_scope` with it.
- **Token endpoint:** Basic credentials that are not form-encoded, two
  authentication methods, a client ID without its secret, a JSON body and
  `GET` are refused; `client_credentials`, `password` and token exchange are
  unsupported; `Cache-Control: no-store`.
- **Codes:** single use, 60 s, burned by any authenticated refusal; a
  replayed code revokes nothing (ADR 082 §7).
- **Refresh tokens:** issued with `offline_access`, rotate on each use, a
  one-minute grace for the replaced one, an older replay ends the grant,
  another client and a wider scope are refused.
- **Access tokens at a resource server:** EdDSA `at+jwt` with a `kid` in the
  JWKS (cached 300 s); `aud` is exactly the client; `iss` is the issuer on
  the app's origin; another client's token from the same project fails the
  `aud` check; an `HS256` header is refused. The token is refused by the
  management API.
- **Revocation (RFC 7009):** another client's token gets `invalid_grant`, an
  access token `unsupported_token_type`, an unknown token 200; a wrong
  `token_type_hint` still revokes; revoking the pre-rotation token ends the
  grant; a request without client authentication is refused.
- **Ending grants:** `revokeUserConsents` ends every grant and asks for
  consent again; deleting a user ends grants and pending codes; signing out
  keeps grants (#3629) and `prompt=none` then gets `login_required`.
- **Consent:** a third-party client with a live session signs the person in
  again before consent, as ADR 081 says.
- **Secret rotation:** `keep_one_day` overlaps, `revoke` ends old secrets at
  once, grants survive, a declared app is refused.
- **Issuer boundary:** forged forwarded headers, other projects, the platform
  issuer and escaped paths are refused.
- **OAuth turned off:** authorize and metadata answer 404, JWKS stays up, a
  code from just before is still redeemable, refresh pauses and resumes.
- **Browsers:** a sign-in handle opened in another browser is refused with a
  clear message; two tabs signing in at once both finish.
