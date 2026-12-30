# ADR 104: A Hosted Login and Custom Domains per Project

> **Status:** Proposed
> **Date:** 2026-12-25
> **Context:** A login page Zitadel serves for a project, on a hostname the
> customer owns, beside the login in the customer's app.
> **Amends if accepted:** [ADR 057](057-login-customization-categories.md)
> (its amendment of 2026-10-24 dropped the login Zitadel serves) and
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md) §1, §3, §5, §6
> (the issuer and its addresses, on such a hostname) and the rejected
> alternative "Zitadel renders the login on a custom domain".
> **Related:** [ADR 036](036-api-credential-planes.md),
> [ADR 047](047-dialect-id-generation.md),
> [ADR 048](048-wide-events-internal-audit-primitive.md),
> [ADR 073](073-session-cookie-per-project.md),
> [ADR 082](082-oauth-and-oidc-server.md) §9 (login-only issuer),
> [ADR 094](094-project-permission-model.md),
> [#4135](https://github.com/zitadel/nextgen/issues/4135)

## TL;DR

- A project can have its login served by Zitadel, on its own hostnames such
  as `auth.acme.com`. The login in the customer's app stays, and stays the
  default of `zitadel setup`.
- A hostname belongs to one project, the first that proves it with a DNS
  record.
- On such a hostname only the login answers, so it can be the login-only
  issuer ADR 082 §9 asks for. The issuer is the hostname itself,
  `https://auth.acme.com`.
- A project can say which domain its passkeys belong to, so that one passkey
  works in the app and on the hosted login.
- Built so far: adding, proving and removing hostnames (§2 to §4), the hosted
  page in the server (§5, §6), which is off by default, and the passkey domain
  (§7).

## Context

ADR 057 and ADR 081 leave every login to the customer's app. The reasons were
that nothing sent users to the page the server used to serve, that it ended a
sign-in without a session, and that sessions and passkeys live on the
customer's origin.

Some cases have no app to put a login in: several apps that share one login,
native apps, and agents that connect to a customer's API and need a consent
page. ADR 081 §2 answers them with a login app that the customer deploys on
`auth.acme.com`. That is a second application to run, update and watch, for a
page that looks the same for most customers. ADR 082 §9 also wants an issuer
whose origin serves nothing but the login, and an app cannot promise that as
well as a host of ours can.

The old objections were about Zitadel's own hostname. A hostname that the
customer owns answers them: the session cookie, the passkeys and the issuer
are the customer's, and they keep them when they move to a login of their own
or to another server.

## Decision

### 1. Two places for one login

The same `<zitadel-login>` is served in two ways: in the customer's app
(ADR 081 §1) and by Zitadel on a hostname of the project. Rules, sessions,
branding and events are the same. A project can use both.

The hosted page takes its look from the project's settings and branding. It
runs no code of the customer. Who needs more builds the page in their app.

### 2. A hostname belongs to one project

A **custom domain** is a resource of a project, `dom_…`, with a hostname and a
status, `pending` or `verified`. It is project configuration written through
the API, not part of a release: DNS changes at its own time, and a rollback
must not take a hostname off the login.

- A hostname is stored in lower case and without a final dot. An
  internationalized name is given in its ASCII form. An IP address, a
  wildcard, a name with one label and the server's own hosts are refused.
- Any number of projects can have the same hostname **pending**. A pending
  domain does nothing and reserves nothing, so nobody can block a name they
  do not own.
- The first project that proves the hostname gets it. The database holds at
  most one verified row per hostname. Every other project is answered
  `409 dom.taken` until the owner removes it. Deleting the project
  removes its domains in the same request, so the hostname is free at once
  and does not wait for the purge of the project's other rows.
- A project has at most 10 domains.

This is unlike an origin (ADR 036), which two projects may both list: an
origin is something a request claims, while a hostname decides which project
answers.

### 3. Proof by a TXT record

`POST …/domains` answers the record to create:

```
_zitadel-challenge.auth.acme.com  TXT  zitadel-domain-verification=<32 hex digits>
```

The value is random and differs for each project and hostname. The record has
a label of its own because `auth.acme.com` will be a `CNAME`, and a name with
a `CNAME` can hold no other record.

`POST …/domains/{domain_id}/verify` looks the record up. A missing record is
`409 dom.not_proven`, which repeats the record. A DNS server that does not
answer is `503`, so a customer does not hunt for a mistake they did not make.
The lookup runs outside the database transaction with a time limit.

A self-hosted server may have no public DNS. `domains.require_dns_proof:
false` lets it trust its administrators; the default is `true`.

### 4. Permissions and events

`domain.read`, `domain.write` and `domain.delete`, which the permission
catalog had reserved, are now real. A domain counts as project configuration.
`domain.added`, `domain.verified` and `domain.removed` record every change
with the hostname.

### 5. Only the login answers there

A request to a project's hostname reaches the login page, its assets, the
calls that page makes and the authorization server's endpoints. Everything
else, such as the Console, the management API and MCP, answers `404`. The page
is served with a strict content security policy and
`frame-ancestors 'none'`. With that the hostname is a login-only issuer.

The server resolves the project from the hostname, never from a parameter, and
only from a verified domain. It reads the request's own `Host`. It does not
read `X-Forwarded-Host`, which any caller can send, so a proxy in front of the
server has to pass `Host` on. `auth.acme.com:443` is the same address as
`auth.acme.com`.

The OAuth issuer is the hostname alone, `https://auth.acme.com`. On an app's
origin it also carries the proxy's path and the project's ID (ADR 081,
amendment of 2026-11-25). Here one project answers, so there is nothing to tell
apart, and the forms with the project's ID answer `404`. The metadata is at
`/.well-known/oauth-authorization-server`, and every endpoint it names is on
the hostname under `/oauth`. That includes token, revocation and the keys,
which an app's issuer has on the server's public base. So a client needs one
address and sees none of ours, and its addresses stay the same when the
customer moves the hostname to another server. The issuer is in every token
that an API checks, so it cannot change once customers use it.

A customer points a hostname at the server before it is proved, and may leave
it there after the domain or the project is gone. The Console and the API must
not appear on it. The server therefore knows its own addresses, and answers
`404` on every hostname that is neither one of them nor a verified domain. Its
own are `server.public_base`, `server.console_origins`, and what no project
can have: an IP address, `localhost` and a name without a dot. An internal
name with a dot, such as `zitadel.default.svc.cluster.local`, goes into
`server.console_origins`. The health checks answer under any name. When the
lookup fails, the request fails.

A verified hostname needs no entry in the project's origins. A sign-in opens
there, and the hostname is an OAuth issuer, because the request arrived on it.
Both use the project's newest primary deployment. Making one still needs a
primary origin, which a project without an app does not have (open
question 4).

What a hostname gave out lasts as long as the project holds the hostname. A
refresh token from a sign-in there is renewed there and nowhere else. Once the
domain is removed or belongs to another project, its refresh tokens are
refused, and an external provider's answer is refused when the hostname
changed hands during the sign-in.

`domains.hosted_login` turns the page on. The default is `false`, and then the
server looks no hostname up.

### 6. The page is a page like any other

The page holds `<zitadel-login>` and the project's publishable key, the
credential made for a browser (ADR 036). It calls the same public endpoints
from the same origin as a page in an app, including the exchange of the
handoff, which sets the session cookie of ADR 073 on the hostname. The Console
signs in the same way. The project secret stays out of it, and the server has
no second way to end a sign-in.

A sign-in that an app started through OAuth goes back to the app. One that
nobody started ends at `/`, which shows who is signed in and signs them out.
The server checks the session before it answers `/`, and sends a visitor whose
session has ended to the login.

### 7. The passkey domain is a setting

A passkey belongs to a domain for good. Without a setting that is the hostname
of the page, so a passkey made on `app.acme.com` does not work on
`auth.acme.com`. The project has a field for it, `passkey_domain`
([#4135](https://github.com/zitadel/nextgen/issues/4135)).

- It is a hostname, or a parent such as `acme.com`, and applies to every page
  on it or under it. A page elsewhere, such as a preview on a shared host or
  `localhost`, keeps passkeys of its own, because a browser refuses any other
  domain there.
- It is accepted only when one of the project's origins or verified domains is
  on it or under it. A public suffix such as `co.uk` or `vercel.app` is
  refused, as browsers refuse it.
- It is project configuration written through the API, like a domain: a
  rollback of a release must not change which passkeys work.
- It widens nothing else. The origins that may run a ceremony stay the ones the
  project admits.
- It is to be set before people make passkeys. A passkey made under another
  domain stops working on the pages the setting covers. Its owner cannot
  replace it alone, because adding or removing a passkey asks for one that
  works: an administrator removes it first. The server does not record a
  passkey's domain, so it cannot tell who is affected (open question 5).
- A caller that names the relying party itself, with the project secret, still
  does.

### 8. Default addresses

Zitadel's cloud can give a project an address before it has a hostname.

- It is not under `zitadel.com`, so a page of a customer never shares a site
  with our own.
- It offers no passkeys unless the project turns them on: they would be tied
  to our domain and lost with the move to the customer's.

### 9. Certificates stay outside the server

The server knows hostnames. It does not talk to a hosting provider and holds
no token of one.

- **In our cloud** a small separate service adds a verified hostname to
  Vercel, which issues the certificate.
- **Self-hosted**, the proxy in front does it. It can ask the server whether a
  hostname is verified before it requests a certificate.

In our cloud the server is one of several services behind Vercel's routes,
which choose by path: `/` is the website's. Before the first customer domain,
a rule in front of them has to send every hostname that is not ours to the
server, which then decides as §5 says. The deployment also has to name its own
address in `server.public_base`. Left to itself it takes the one Vercel
reports, which is the shortest production domain of the project and so can be a
customer's: the Console and the API would answer there. A production build that
serves customers' hostnames without the setting fails.

The `CNAME` record a customer needs for our cloud joins `dns_records` with
that service. The field is a list for this reason.

## Order of work

1. Custom domains: add, prove, remove (§2 to §4).
2. The hosted page (§1, §5, §6).
3. The passkey domain (§7).
4. Our cloud: default addresses and certificates (§8, §9).
5. The self-hosting guide.

## Consequences

- A customer gets a login on their hostname with two DNS records and no
  application to run.
- Zitadel serves a page again, and it is as exposed as any sign-in page. The
  limit on password attempts
  ([#1356](https://github.com/zitadel/nextgen/issues/1356)) has to be in place
  before customers use it.
- ADR 081's login app stays the answer for who wants their own code around the
  login.
- The [configuration surface](../design/platform/configuration-surface.md) no
  longer says that Zitadel manages no domains.

## Rejected alternatives

- **Only the login app of ADR 081:** right for who wants code around the
  login. For everyone else it is an application to run for a page that we
  could serve.
- **A login on Zitadel's hostname only:** passkeys and tokens would be tied to
  our domain, which ADR 081 already rejected.
- **The origins of a project as its domains:** an origin may be a pattern, two
  projects may share it, and nobody proves it.
- **Reserving a hostname when it is added:** anyone could block a name they do
  not own.
- **Proof by an HTTP file or by the `CNAME`:** a file needs a site on the
  hostname, which has none yet, and a `CNAME` to a shared name does not say
  which project it is for.
- **Domains in the release:** a rollback would take the login off its
  hostname.
- **Certificates issued by the server:** every hosting model does this better
  in front of it.

## Open questions

1. A hostname can change hands while the first project still holds it. Should a
   new proof by another project take it over after a check, or only support?
   Today the first project has to remove it.
2. Should the server look the record up again from time to time and drop a
   domain whose record is gone?
3. Which domain carries the default addresses, and are custom domains part of
   every plan?
4. A deployment to `primary` needs a primary origin. Should a verified domain
   count as one, so that a project with no app can deploy its login? The
   link target of a project ([ADR 081](081-customer-hosted-login-and-oidc-provider.md),
   amendment of 2026-12-24) must also be on a primary origin, so a link cannot
   open the hosted login yet.
5. Changing the passkey domain of a project whose users have passkeys can lock
   out who has no other way to sign in. Should the server record the domain of
   each passkey, so that it can say how many are affected and let their owners
   replace them?
