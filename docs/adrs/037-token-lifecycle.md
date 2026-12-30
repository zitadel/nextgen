# ADR 037: Token Lifecycle

> **Status:** Accepted
> **Date:** 2026-06-30
> **Context:** Evolution of session security
>
> **Amended 2026-11-25** (Personal Access Tokens): personal access tokens are
> added as a bridge to the management API, on the conditions of
> [ADR 036](036-api-credential-planes.md#amendment-2026-11-25-the-management-api-accepts-platform-bearers).
>
> **Amended 2026-12-01** (Storage, Refresh token Rotation & Replay
> detection): a grant keeps one row, and the token a rotation replaced is
> answered once more for a minute.
>
> **Amended 2026-12-03, Proposed** (Refresh token Rotation & Replay
> detection, Revocation propagation): a refresh grant outlives the session
> it was given in, with an idle and an absolute lifetime of its own, and
> ends only on the events
> [ADR 082 lists](082-oauth-and-oidc-server.md#amendment-2026-12-03-what-ends-a-grant).
>
> **Amended 2026-12-11** (Revocation propagation): every access token the
> OAuth server issues names its session, so where Zitadel takes the token it
> stops at once when its session, grant or user ends. An API outside Zitadel
> that verifies the token itself sees none of this, and the token burns out
> there.

## Context

A production IAM system must have a clear server-authoritative model for
sessions and tokens. The platform has session/auth-attempt primitives and token
metadata, but lacks a consolidated architecture for token classes, refresh token
rotation/ binding/replay detection, revocation semantics, and how
logout/password/factor changes invalidate credentials. This ADR will define the
authoritative session model, token families, revocation propagation, and
incident/administrative invalidation flows. Without this, token misuse,
inconsistent invalidation, and recovery gaps become likely.

## Decision

|                | Audience        | Owner  | Token type     | Lifespan                           | Note                                                                                                                                                                                                                     |
|:---------------|:----------------|:-------|:---------------|:-----------------------------------|:-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Session Tokens | First-party app | Server | Opaque         | Session bound                      | First-party applications need to know whether a session is still active or revoked, whether the user was deactivated,... Those are better served by an authoritative session row than by a self-contained browser token. |
| Access Tokens  | Third-party app | Client | Self-contained | Short: minutes (default 5 min)     | For short-lived edge tokens we optimize for performance. If a token is self-contained, no database or even api call is required. This reduces system-load and increases responsiveness of the applications.              |
| Refresh Token  | Auth server     | Client | Opaque         | Long: days/weeks (default 2 weeks) | Because refresh tokens are long-lived, they need to be single-use. This is to mitigate replay attacks. Refresh tokens need to be exchanged for access-tokens. In the token response, a new refresh token is provided.    |

### Self-contained tokens

By default, we use signed JWTs according to [RFC7519](https://datatracker.ietf.org/doc/html/rfc7519)
But other token types might be supported in the future, like SAML assertions.
All self-contained tokens should contain some default fields:

- Issuer: the service which issued the token
- Target audience: for who is the token intended
- Subject: who is the token authenticating
- Expiration time: until when is the token valid
- Access-scope: what is the user authorized to do

For example, the claims of a JWT would look like this:

```json
{
  "iss": "https://auth.example.com",
  "sub": "123456789",
  "aud": [
    "the_audience_"
  ],
  "iat": 1516239022,
  "exp": 1516249022,
  "scope": "openid email"
}
```

### Opaque tokens

For opaque tokens, we use an encrypted JWT (JWE). This is done because it is an
established standard. We can use vetted libraries to establish this.

An opaque token always contains a `jti` claim so that the server can verify that
the token is still active. Additional claims can be added to minimize the amount
of database round-trips and required compute to validate whether a token is
active. E.g.: a session token will have the `session_id` claim so that the
server can validate whether the session/user is still active.

### Storage

Session- and refresh-tokens should be stored on the server because they need to 
be revocable. The stored representation should be minimal: only the token ID. 
All other information can be retrieved from the token itself. Since all tokens 
are signed, we can trust the information encoded in them; we only need to ensure 
the tokens are active.

Keeping the data in the database at a minimum and trusting the data in the tokens
allows for faster token validation in cases where high throughput is required.

Once a token is revoked, its record is deleted from the database. Validation
resolves the `jti` against the record, so a token whose record is gone fails —
the same answer an unknown token gets, which is what a bearer should learn
either way. Deleting rather than marking also keeps the tokens table free of
rows that grant nothing, so it does not need a sweeper to stay bounded.

### Refresh token Rotation & Replay detection

To mitigate token interception and misuse, refresh tokens are single use. When
a refresh token is used, it is removed/marked as used/inactive in the database.
In the token response at the end of its exchange, a new refresh token is
returned. This token can be used for the next refresh.

**Amended 2026-12-01.** Clients do present a refresh token twice without
having been robbed: a response is lost and the request retried, or two
processes of one client share a grant and refresh at the same moment. An
authorization server that ends the grant on every second use signs those
people out. So:

- The token a rotation replaced is answered for
  `RefreshTokenReuseGrace`, one minute, and with the token that replaced
  it: no second token becomes current, so the grant still has one live
  token however many callers repeat.
- Any other token of the grant, one replaced longer ago or replaced twice,
  is a copy someone should not have. Its use deletes the grant, which ends
  it for every holder, and writes `auth.token.revoked`.
- A refused refresh answers `invalid_grant` with one description, whatever
  ended the grant.

A grant therefore stores one row for all the refresh tokens it issues, not
one per token: its id, the id of the current token, the id of the one it
replaced and when, the client, user and session it is looked up and ended
by, and the key it is bound to, if any
([ADR 082](082-oauth-and-oidc-server.md), amendment of 2026-12-22). What the
grant is for (issuer, resource, scopes) is sealed in the token, as
[Storage](#storage) has it. With a row per grant a rotation adds
no row, and the server tells a replaced token from one that never existed,
which deleting on use could not. A grant that ends is deleted. One that
expires without being presented again leaves its row, as an expired session
does: nothing sweeps either yet.

A refresh token lasts `RefreshTokenTTL`, two weeks, from each rotation, and
never longer than the session its grant was given in
([ADR 082 §9](082-oauth-and-oidc-server.md#9-registration)).

**Amended 2026-12-03, Proposed.** A grant no longer ends with its session.
A refresh token lasts 30 days from each rotation (idle), and the grant 90
days from when it was given (absolute), whichever ends first
([ADR 082](082-oauth-and-oidc-server.md#amendment-2026-12-03-what-ends-a-grant)).

[RFC7009 for token revocation](https://datatracker.ietf.org/doc/html/rfc7009#section-2.1)
states:

> The invalidation takes place immediately, and the token cannot be used again
> after the revocation.

However, experience learns that some clients do not handle this well. Therefore,
The revocation endpoint will be idempotent using an idempotency header. Making
it idempotent without header would create a security issue because a leaked
refresh token can be reused to fetch an access token and new refresh token.

### Revocation propagation & invalidation semantics

When a security event occurs (explicit logout, password reset, multifactor
credential removal, or administrative user blocking), invalidation propagates
via two distinct operational models.

1. First-Party Surfaces (Immediate): Session tokens evaluate directly against
   the server on every single call. Administrative lockouts or logouts take
   effect instantly on all first-party UI/UX applications.
2. Third-Party Edges (Eventually Consistent):
    - Active Access Tokens cannot be revoked clients will still use them but 
      naturally burn out at the end of their lifespan.
    - Refresh tokens need to be exchanged for access-tokens. So once
      they are revoked they won't be usable anymore and access has been revoked.

**Amended 2026-12-03, Proposed.** These events are not all one class. A
logout ends the session, the first-party surface, and no refresh grant: an
agent the person connected keeps working, as OpenID Connect asks of a grant
with `offline_access`. A password the person changes, or a factor added or
removed, ends no grant either. A password set for the person by someone
else or by recovery, an administrative block, a deleted user, a revoked
consent and a reused refresh token end grants. An access token issued from
a grant is checked against the grant on every call, so it stops at once
rather than burning out
([ADR 082](082-oauth-and-oidc-server.md#amendment-2026-12-03-what-ends-a-grant)).

**Amended 2026-12-11.** Every access token the OAuth server issues names its
session in `sid`, and its grant in `grant_id` when it has one, whether its
audience is an API or the client itself. Where Zitadel takes the token, at
its own API and at userinfo, it checks on every call that the session lasts,
that the grant stands and that the user is active, so the token stops there
at once ([ADR 082](082-oauth-and-oidc-server.md), amendment of 2026-12-08).
An API outside Zitadel that verifies the token's signature on its own sees
none of these events: there the token still burns out when it expires
([ADR 082 §7](082-oauth-and-oidc-server.md)).

## Notes

### Opaque access-tokens

Opaque access tokens are out of scope. Since one of the primary advantages is 
token size, and we use a JWE for opaque tokens, that advantage is no longer
there.

### Introspection

Token introspection requires tokens to be stored in the database, or at least
a token id. Since we do not store any data for access-tokens, this is not
possible right now.

### Personal Access Tokens

PATs are out of scope for now as well. They do not provide any extra value yet
in the MVP.

**Amended 2026-11-25:** PATs are added as a bridge to the management API: a
remote MCP client presents one until OAuth consent and client registration
ship. A PAT has a required expiry, can be revoked, makes its
owner the actor of the events it causes, and is never a client's identity
([ADR 036](036-api-credential-planes.md#amendment-2026-11-25-the-management-api-accepts-platform-bearers)).
