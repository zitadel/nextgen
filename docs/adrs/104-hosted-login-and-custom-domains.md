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
- On such a hostname only the login answers (decided on 2026-12-31). The API
  and MCP stay on the server's own address, and no project secret or person's
  token is taken on the hostname. So it can be the login-only issuer ADR 082 §9
  asks for. The issuer is the hostname itself, `https://auth.acme.com`.
- The API's answers name every address, so nobody has to put one together.
- A project can say which domain its passkeys belong to, so that one passkey
  works in the app and on the hosted login.
- A server can give a project a name under a domain of the server's operator,
  so that a project has a hosted login before it has a hostname.
- Built: everything in the server (§1 to §9). The page and the names are off by
  default. Routes and certificates in our cloud are not built (§10).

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
- A name under `.localhost`, such as `acme.localhost`, is accepted only by a
  server whose own address is on the local machine. There is nothing to prove,
  because nobody else gets to such a name, so it is verified at once. Its login
  is on the scheme and port of the server, `http://acme.localhost:8080/login`.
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
calls that page makes and the authorization server's endpoints. The page is
served with a strict content security policy and `frame-ancestors 'none'`.
With that the hostname is a login-only issuer.

Everything else answers `404 req.wrong_host`: the Console, the management API,
MCP and the calls of another project. The error names the project, the API's
address and MCP's, so that a program or an agent that took the login's address
for the server's finds its way. A person gets a page with a link to the login.
It is a `404` because the path is not there. `421` makes some clients repeat
the request, and `401` or `403` would send the caller to look for a mistake in
the credential.

That the whole API does not move to the hostname, as it does with a custom
domain at Auth0, was decided on 2026-12-31, for three reasons:

- **The customer's DNS decides where the hostname leads, and it can lapse.** A
  person's token opens all of that person's projects, and a project secret
  opens the whole project, so neither is to be sent there. The page's calls
  refuse a request with an `Authorization` header before anything reads it. A
  caller learns that on the first try and not on the day the hostname leads
  elsewhere. An OAuth client's credential and a user's access token belong to
  this issuer, and its endpoints take them.
- **Agents and tools need one address that is known before the project is.** A
  sandbox allows hosts before it starts, one MCP connection reaches every
  project, and Terraform creates a project and configures it in one run.
- **Creating a project is on the server's address anyway**, because there is
  no project yet.

The paths are the same on every address, so the calls a user's app makes can
come to the hostname later without breaking anything.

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
`server.console_origins`. A name under `.localhost` that no project has is the
server's too. The health checks answer under any name. When the lookup fails,
the request fails.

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

The page holds `<zitadel-login>` and no key. It calls the same public endpoints
from the same origin as a page in an app, including the exchange of the
handoff, which sets the session cookie of ADR 073 on the hostname. The Console
signs in the same way. The exchange takes a credential: the server adds the
project's publishable key (ADR 036), as an app's SDK proxy adds its own, but not
to a call that another site makes a browser send. The project secret stays out
of it, and the server has no second way to end a sign-in.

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

### 8. The answers name the addresses

An address is something the API answers and nobody puts together. Creating,
reading and updating a project answers:

| Field | Address |
| --- | --- |
| `api_url` | The API for this project |
| `mcp_url` | The MCP endpoint for it; `null` on a server without one |
| `login_url` | The hosted login |
| `issuer` | The OAuth issuer of the hosted login |

`login_url` and `issuer` are `null` until the project has a verified domain on a
server that serves the hosted login. Each domain answers its own two. With
several domains the project's are those of the one verified first, so that a
further one changes nothing an app already uses.

An address can then change its form, for example carry a region, without a
client that has to know the rule. One client still has a rule: the CLI derives
the MCP address it writes to `.mcp.json` from the server's address. It has to
read `mcp_url` before that can differ from project to project.

### 9. The server can give a project a name

`domains.projects_domain` is a domain whose wildcard, in DNS and in a
certificate, leads to the server. With it, `POST …/domains` without a
`hostname` gives the project a name:

```
01kwh1p4mys7f0n9wd3p2e4ym5.<projects_domain>
```

The setting is empty by default, and then such a request is refused.

- **The name is the project's ID**, in lower case and without its prefix. No
  other project ever gets it, and the project gets the same one again after it
  removed it. It tells nobody whose project it is, and nobody can choose one
  that looks like a bank's.
- **Only a project that a team owns gets one** (`409 dom.project_unclaimed`).
  Anybody can create a project without an account, and a public login page on
  the operator's domain invites phishing. A hostname of the customer's own
  needs no claim. A server without a platform project knows no claims and asks
  for none.
- **Only the server gives them.** A request that spells out a name under
  `projects_domain` is refused (`400 dom.reserved`).
- **It is a custom domain in all else.** It is verified at once, counts towards
  the 10 and can be removed.
- **A hostname of the customer's own goes first.** As soon as one is verified,
  the project's `login_url` and `issuer` are on it, which can be too early
  (§10). The given name keeps answering until the project removes it, so nobody
  is locked out on that day.
- **It is where a customer's `CNAME` points.** `dns_records` of the customer's
  own hostname then has a second record, with the project's given name as its
  target, whether or not the project asked for that name. A target of its own
  for each project lets a project move without a change to the customer's DNS,
  which neither a shared name nor the hosting provider's does. A whole domain
  such as `acme.com` takes no `CNAME`, so the hostname is one under it.
- **It offers passkeys.** One made there does not work on another hostname
  later, which the API, the CLI and its skill say where they give the name. An
  earlier version of this record switched them off instead. That would show
  people a step with nothing to do but skip it, in every project, for the sake
  of those that move later. A server can bridge such a move with
  `/.well-known/webauthn` on the given name (related origins).

For our cloud this record proposes:

- A domain that is not under `zitadel.com`, so a customer's page never shares a
  site with ours, and that is on the Public Suffix List, so that a browser
  treats two projects as two sites.
- The region in it, with one `projects_domain` for each region's server, such
  as `eu1.login.example`. DNS alone then leads a project's name, and every
  `CNAME` to it, to the right region. The server needs no rule for regions.

### 10. Certificates stay outside the server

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

That service also has to report when the certificate is ready, which a domain's
answer does not say yet. Until then a project's `login_url` and `issuer` have to
stay on the name the server gave. Today they move with the TXT proof, when the
`CNAME` can still be missing, or lead to the login a customer is moving away
from, and an app that reads them sends people to a page that does not open. A
server without such a service can take the first request for the hostname as the
sign.

## Order of work

1. Custom domains: add, prove, remove (§2 to §4).
2. The hosted page (§1, §5, §6).
3. The passkey domain (§7).
4. The addresses in the answers and the names the server gives (§8, §9).
5. Our cloud: the domain for those names, routes, certificates and the report
   that a hostname is ready (§9, §10).
6. The self-hosting guide.

## Consequences

- A customer gets a login on their hostname with two DNS records and no
  application to run.
- A project has two addresses: the server's for whoever manages it, and its own
  for its users. The answers name both.
- Zitadel serves a page again, and it is as exposed as any sign-in page. The
  limit on password attempts
  ([#1356](https://github.com/zitadel/nextgen/issues/1356)) has to be in place
  before customers use it.
- The names the server gives are login pages on the operator's domain. Our
  cloud needs a quick way to take one away before it gives any out (open
  question 6).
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
- **The whole API on the project's hostname:** §5 says why not. It would also
  leave two addresses to know, because a project is created on another one.
- **The calls of the user's app on the hostname too:** a smaller step of the
  same kind. It can still be added, and nobody has asked for it.
- **One login address for all projects, with the project in the path:** a
  browser takes them for one site. Passkeys, saved passwords and stored data of
  one customer's login would show up in another's.
- **Given names that are random or chosen:** nobody could name a random one as
  a `CNAME` target before the project asked for it, and it would be another one
  the next time. A chosen one invites names that look like somebody else's.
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
3. §9 is a proposal, built behind a setting that is off: that our cloud gives
   such names at all, that a project has to be claimed for one, the region in
   the name and the name as `CNAME` target. If it does, which domain carries
   them? And are custom domains part of every plan?
4. A deployment to `primary` needs a primary origin. Should a verified domain
   count as one, so that a project with no app can deploy its login? The
   link target of a project ([ADR 081](081-customer-hosted-login-and-oidc-provider.md),
   amendment of 2026-12-24) must also be on a primary origin, so a link cannot
   open the hosted login yet.
5. Changing the passkey domain of a project whose users have passkeys can lock
   out who has no other way to sign in. Should the server record the domain of
   each passkey, so that it can say how many are affected and let their owners
   replace them?
6. How does an operator take a given name away from a project that abuses it?
   An administrator can delete the project. Deleting only the domain does not
   last, because the project can ask for the name again.
7. Should the login run as a service of its own, apart from the API? It would
   need a switch for a server that answers only projects' hostnames.
