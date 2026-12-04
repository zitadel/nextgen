# Identity Model: Users, Applications and Connections

> **Status:** The application half, [Applications](#applications) and what
> [Principals](#principals) says of clients, is accepted (2026-11-25) with
> the amendments below. The rest is a draft for discussion, and the names are
> proposals too, except Application and Client; see [Names](#names).
>
> **Date:** 2026-10-28
>
> **Updated:** 2026-12-04
>
> **Amended 2026-11-25:** an agent is an application, and a client can act as
> itself or for a user; there is no separate agent kind, and no impersonation
> ([ADR 082 §7](../../adrs/082-oauth-and-oidc-server.md#7-tokens)).
>
> 1. The authorization principal type `agent` becomes `client`. In the event
>    `actor_type` and the three `*_by_type` enums, `agent` is removed and
>    `service` is the kind of a client acting as itself; a personal access
>    token's actor is its owner's kind ([What changes](#what-changes)).
> 2. Every client that is a principal has an owner, a user or a team. When a
>    user owner is removed, ownership moves to a team or the client is
>    suspended. A client acting for its owner never holds more than its owner.
> 3. An application may be labelled `agent`; the label changes policy and
>    audit, not the model.
> 4. An agent that must be a user gets a linked user, one to one, owned by
>    the client's owner (open question 6).
>
> **Proposed 2026-12-04:** a connection maps the people it vouches for into a
> team, and an identity assertion is one more config a connection holds
> ([Where a connection's people land](#where-a-connections-people-land)).
> Draft for discussion, as the rest of the connection half is. It answers the
> second half of open question 3.
>
> **Builds on:** [#1283](https://github.com/zitadel/nextgen/issues/1283)
> (the resource and access model),
> [#1425](https://github.com/zitadel/nextgen/issues/1425)
> (Application and Client),
> [#2430](https://github.com/zitadel/nextgen/pull/2430) (applications,
> machine identities and client credentials),
> [ADR 082](../../adrs/082-oauth-and-oidc-server.md),
> [IdP connections](../idp/1-resource-model.md)
>
> **Reopens:** the 26 Oct agreement that user schemas describe every identity
> type, machines included

## Goal

A developer, or an agent working for one, meets Zitadel's nouns before
anything else. Three should be enough, named the way the rest of the market
names them, and each thing a developer wants to do should be one object, or
one config on one, written in one call.

Zitadel sits between two sides. On one side are the parties that rely on it:
applications that sign users in with it, call APIs with its tokens, or
receive users from it. On the other are the parties it relies on: the
providers users sign in with, the directories that provision them, the CI
systems that vouch for workloads. The model gives each side one noun, and
each holds a config per protocol it speaks.

The v4 lessons point the same way. A backend that serves an API and calls
other APIs ended up as two apps and a machine user, each with its own
credential, and only the machine user could hold permissions. And every app
took a project first, then the app in it, then its roles and keys, each a
call that needed the id the last one returned ([One call](#one-call)).

## The model

| Noun | Is | Holds |
| --- | --- | --- |
| **User** | A person who signs in | Properties and sign-in methods, defined by a user schema per kind of person |
| **Application** | Anything that uses Zitadel: a web or mobile application, a backend, a service account, a SaaS product, or an agent calling APIs and MCP servers, Zitadel's own included | Any number of configs: OAuth clients (an OIDC client is one that asks for `openid`), SAML IdP configs, SCIM provisioning configs, and the APIs it serves, MCP servers among them, each with its mappings. A confidential client can be a principal: it acts as itself, or for a user by delegation |
| **Connection** | Anything Zitadel trusts upstream: Google, a customer's Entra and the agents it runs, GitHub Actions, a SCIM directory | Any number of configs: OIDC and OAuth RP, OIDC WIF, identity assertion, SAML SP and SCIM provider configs, with the mappings |

The two sides mirror each other:

| | Application (Zitadel is the authority) | Connection (Zitadel trusts it) |
| --- | --- | --- |
| OIDC and OAuth | Clients: Zitadel is the provider | RP configs: Zitadel signs users in upstream |
| Workloads | A client is the principal a workload acts as | OIDC WIF: Zitadel accepts a workload's token |
| Identity assertions | Later: Zitadel issues one for a user to an application's client, through token exchange ([ADR 082 §11](../../adrs/082-oauth-and-oidc-server.md#11-later)) | Assertion configs: Zitadel accepts one that names a user, and the client gets a token for that user without a sign-in page |
| Agents | The customer's own agents, and third parties that registered | External agents, which a trusted party runs and vouches for; the mapping says which client each becomes |
| SAML | IdP configs: Zitadel signs users into the application | SP configs: Zitadel trusts the upstream IdP |
| SCIM | Provisioning configs: Zitadel is the SCIM client and pushes users into the application | Provider configs: Zitadel is the SCIM server, and the upstream pushes users in |
| Mappings | User properties to claims, attributes and SCIM | Claims, attributes and SCIM to user properties, a person to a team, or a workload to a client |
| Principals | A client can be one | None of its own |

Every config type has a published JSON Schema, as the IdP connection has
today, so a file, the API and the CLI share one shape, and an agent validates
a config before it deploys it.

### Users

- A user is a person. Machines are not users: software is an application.
- User schemas keep their role: they define the kinds of people, their
  properties, and how each kind signs in.
- A user is a principal: it holds grants, joins teams and owns personal
  access tokens, as a principal client does ([Principals](#principals)).

### Applications

An application is one piece of software, and it holds as many configs as it
needs:

- **Clients**, any number: a web client, a mobile client, a backend, a deploy
  job. Each has its own type, credentials and grants, and at most one OAuth
  config, with its grant types and redirect URIs; an OIDC client is an OAuth
  client that asks for `openid`. A confidential client without one holds
  only credentials, such as PATs for a tool that accepts nothing else, and
  can turn on client credentials later without becoming a new principal.
- **SAML IdP configs**, for a service provider that signs its users in
  through SAML.
- **SCIM provisioning configs**, for an application with its own user store:
  Zitadel is the SCIM client and keeps the application's users in step,
  creating, updating and deactivating them.
- **APIs** the application serves, MCP servers among them: an identifier,
  which is the `aud` of tokens for it, and scopes. A token is for one API
  ([RFC 8707](https://www.rfc-editor.org/rfc/rfc8707)). The API also names
  the clients that may introspect its tokens
  ([RFC 7662](https://www.rfc-editor.org/rfc/rfc7662)), as
  `introspection.clients` did in
  [#2430](https://github.com/zitadel/nextgen/pull/2430), and they
  authenticate as they do at the token endpoint.
- **Dynamic registration**, when the project opens it
  ([ADR 082 §9](../../adrs/082-oauth-and-oidc-server.md#9-registration)):
  agents that register themselves, the ways ADR 082 §9 allows, become
  third-party clients of the application, each kept as a record of its own
  outside the application's document, so a deploy never revises or removes
  one. They register at the project, since an endpoint per application would
  need an issuer per application, and reference the application whose API
  their first authorization request names as `resource`, which MCP
  requires. A later request for another application's API is refused. Until
  its first request such a client belongs to no application.

**A client can be a principal.** A client that authenticates as itself, with
a key, a secret or a WIF mapping, gets tokens whose `sub` is the client, and
it holds rights the way a user does ([Principals](#principals)):

- **Its own roles**, for the calls it makes as itself.
- **Delegate**: get a token for a user it acts for, through token exchange
  ([RFC 8693](https://www.rfc-editor.org/rfc/rfc8693)). The token's `sub` is
  the user and its `act` names the client, so every API sees both. A
  third-party client delegates only for users who consented.

There is no impersonating right: Zitadel issues no token for a user that
hides who acts.

**A principal client has an owner**, a user or a team. When a user owner is
removed, ownership moves to a team or the client is suspended. A client
acting for its owner never holds more than its owner.

A principal client can also carry attributes, such as a warehouse ID,
validated by a schema the developer ships and mapped to claims the way user
properties are ([#1283](https://github.com/zitadel/nextgen/issues/1283)
scenario 6). The model allows them, so they can ship later.

A public client, such as a SPA or a mobile application, is never a principal:
it only acts for the user who signed in. Every client states its `type`,
public or confidential ([RFC 6749 §2.1](https://www.rfc-editor.org/rfc/rfc6749#section-2.1)),
and its preset fills it. Zitadel never infers it from credentials, which are
written on their own and can arrive after the client
([One call](#one-call)), and it refuses a credential, client credentials or
token exchange on a public client.

That covers machines without machine users:

- A **service account** is an application whose client is a principal.
- A **backend that serves an API and calls others** is one application, with
  an API and a client, not v4's two apps and a machine user.

**A confidential client holds several credentials at once**, of any kind:
secrets, keys and PATs. Each is named and is rotated or revoked on its own,
so moving from a PAT to client credentials, or from a secret to a key, adds
the new one and revokes the old one later, and the client, its `sub`, its
grants and its history stay
([#1283](https://github.com/zitadel/nextgen/issues/1283) scenario 5). So a
client's authentication methods are a set, not RFC 7591's single
`token_endpoint_auth_method`.

**An agent is an application too**, whoever built it. How it gets tokens
depends on whom it works for, whose API it calls, and who vouches for it:

- **For itself**, such as a job that reprices the catalog every night: its
  client is a principal with its own permissions, and authenticates with a
  key, or through WIF with no stored secret.
- **For a user**: the user signs in and consents to the agent, or the agent
  exchanges a token it got from the user, with its delegate right. Either
  way the token's `sub` is the user, and the token names the agent too, as
  its `client_id` and, after an exchange, in `act`.
- **As a third party**, such as Claude or ChatGPT calling an application's
  MCP server: it registers at the project, references that application
  (ADR 082 §9) and acts for the users who consent. It holds no rights of its
  own until the project grants them.
- **On Zitadel itself**, through Zitadel's API or MCP server: Zitadel's own
  project, the platform project, is a project like any other, so its API is
  one more API and the same rules apply. The agent acts for the developer
  who connected it, or holds permissions of its own.
- **External**, when a party Zitadel trusts vouches for it, such as an agent
  that runs in a customer's Entra: it comes in through that party's
  connection, and the mapping says which client it becomes, as for a CI
  workload.

Agents delegate: a delegated token names the agent in `act`, so an API can
set limits for agents, and Zitadel can refuse what only a person may do,
such as claiming a project. A support or admin act-as is a delegation the
user did not grant, named and recorded the same way.

There is no agent kind. An application may be labelled `agent`; the label
changes policy and audit, not the model. An agent that must be a user, for
APIs that accept only user tokens, gets a linked user, one to one, owned by
the client's owner.

### Connections

A connection is one upstream party, and it holds as many configs as it
needs, with the mappings between them:

- **OIDC and OAuth RP configs**, any number: Zitadel signs users in at the
  upstream provider.
- **OIDC WIF configs**: Zitadel accepts the tokens that CI systems, clusters,
  clouds and agent platforms issue to their workloads and agents, so neither
  needs a secret.
- **Identity assertion configs**: Zitadel accepts a signed assertion that
  names a user, which the user's client sends in place of a sign-in
  ([RFC 7523 §2.1](https://www.rfc-editor.org/rfc/rfc7523#section-2.1), MCP's
  enterprise-managed authorization). The issuer is the upstream IdP itself,
  or a party that vouches for the members of an organization it runs.
- **SAML SP configs**: Zitadel signs users in at an upstream SAML IdP.
- **SCIM provider configs**: the upstream provisions users and groups into
  Zitadel.

The mappings say:

- how each config's claims, SAML attributes or SCIM attributes become user
  properties, since each protocol names them its own way, and when a user is
  created on first sign-in;
- where each config finds the shared subject, so a user that SCIM created
  signs in through OIDC without a linking step;
- which client a workload or an external agent becomes, by the claims in its
  token (for GitHub Actions, the repository and the branch);
- which team the people it vouches for join
  ([Where a connection's people land](#where-a-connections-people-land)).

#### Where a connection's people land

Proposed 2026-12-04. A connection says who a person is. What that person may
do stays where it is today, in grants, and a team mapping joins the two.
Each layer answers one question:

| Layer | Answers | Holds |
| --- | --- | --- |
| Connection | Whom does Zitadel trust, and how does it check them? | The issuer, the keys and the configs |
| Mapping | Who does the person it vouches for become? | Which user, found or created, and which teams that user joins |
| Grants | What may that team do? | The team's roles, as today ([Principals](#principals)) |

**A mapping gives a membership, never a role on a resource.** A connection
that granted roles itself would be a second place that answers "who can
touch this", beside the grants. A person who lands in a team holds what the
team holds, and the console's effective-access view names the connection as
the path.

- A team mapping is a list of rules, each a team and an optional `when` over
  the config's claims, as a client mapping is: everyone the connection
  vouches for, or those whose `groups`, hosted domain or tenant claim says
  so.
- A membership records the connection that gave it. When the upstream stops
  vouching for the person, or a rule stops matching, only that membership
  ends; one an admin added by hand stays.
- A person the mapping creates is owned as [hierarchy](hierarchy.md) has it:
  team-owned when the connection is a team's, self-owned when it is the
  project's.

**B2C, B2B and workforce are the same three layers.** They differ in who
owns the connection, where it lands people and who it may create:

| | Who owns the connection | Where its people land | Whom it creates |
| --- | --- | --- | --- |
| B2C | The project, as code: Google, Apple | No team | Anyone who signs up |
| B2B | The customer's team, through the API: its Entra, Okta or Claude organization | That team, and no other | People of the domains the customer verified |
| Workforce | The project, as code: the company's own IdP | A staff team, or teams by a group claim | Everyone the IdP vouches for |

A product can hold all three at once. Zitadel's own cloud is one: anyone
signs up, a customer's team would bring its IdP, and Zitadel's staff would
land in a staff team that owns Zitadel's own projects.

**Two rules keep a mapping from being a way around the others:**

- **Writing a mapping needs what adding a member needs.** A mapping is a
  standing way into a team, so whoever writes or changes one must hold, on
  every project the team holds a role on, at least that role
  ([ADR 094 §7](../../adrs/094-project-permission-model.md#7-team-membership-that-confers-a-project-role)).
  A team's own connection maps into its own team only. A declared connection
  may map into any team of its project, and the release that carries it is
  the project admin's act.
- **Matching a user who already exists needs proof.** A config finds its
  person by an identity link, its issuer and subject, or by an address on a
  domain verified for the connection. A config that carries neither, such as
  an assertion from a party that knows the person only by email, signs in
  only people who are already members of the team it maps to, and creates
  none.

**A mapping never makes an operator.** An operator is a user's own
assignment, which no team can hold, so that nobody who manages a roster can
make one ([ADR 075 §2](../../adrs/075-platform-operators.md#2-operator-assignments-live-in-the-platform-project)).
A staff team owns projects and holds ordinary roles, and the people who
operate the deployment stay named one by one.

**One upstream party is one connection.** An assertion the company's IdP
signs is one more config on that IdP's connection, and finds its person by
the subject the sign-in config linked. An assertion another party signs for
the same people, as Claude does for the members of a Claude organization, is
a connection of its own, since the two share no subject.

### Principals

A principal is what a token acts as: a user, a principal client, a team, or
the project itself through its secret. A public client never is one.

**Grants give principals roles**, directly or through a team:

- **On an application.** Which users may use an application, and with which
  of its roles, is a grant on the application, as v4 had them on projects. A
  principal client is granted the same way, so one service calling another
  is a grant of client A on application B. Zitadel's own permissions, such
  as deploying a release, are granted on the project, as they are to a user.
- **Per client.** The deploy client may ship a release, the assistant reads
  the catalog and delegates, and the web client holds nothing of its own. A
  grant to a whole application would at most be a console shortcut.
- **Through a team.** A client joins a team as a user does, so an agent on a
  team is a client in it. `team_memberships` is keyed by `user_id` in all
  three dialects today, so it gains a principal type.
- **From the release or the API.** The developer's grants for its own clients
  ship in the release with its applications, so the deploy that adds a
  client gives it its rights. Grants to users and to teams are data, written
  through the API.

**Delegate is a role like any other.** Users and clients hold it, directly or
through a team, over one user, a schema's users or a team's users. An
operator's act-as is a delegation the user did not grant, never a token
without `act`. What act-as needs on top:

- a switch before act-as can be granted at all, as v4's impersonation
  setting was ([open question 2](#open-questions));
- an audit of every exchange and act-as, naming the holder, the user acted
  for and the path the right came from: directly, or through which team;
- the effective holders in the console, so "who can act as Acme's users"
  lists those who hold it through a team too.

**Personal access tokens belong to a principal**, never to the person who
minted one. A tool that takes nothing but a static bearer token, such as a
Grafana data source, a CI plugin or a webhook sender, then needs no person's
token, which breaks when that person leaves.

**Amended 2026-11-25:** personal access tokens come as a bridge, on four
conditions
([ADR 036](../../adrs/036-api-credential-planes.md#amendment-2026-11-25-the-management-api-accepts-platform-bearers)):
a required expiry, the token's owner as the event's actor, revocation, and
never a client's identity. Where this document gives a client PATs, those
conditions win.
[ADR 095](../../adrs/095-personal-access-tokens.md) records them: a PAT
belongs to a person homed in the platform project and acts as them, so the
"belong to a principal" paragraph above and `sk_proj` and `sk_team` becoming
PATs are not what was built.

- A PAT acts with its owner's rights and ends with its owner.
- Whoever may manage the owner manages its PATs: creates, lists, rotates and
  revokes them. The creator is kept for audit only.
- The project's and a team's secrets, `sk_proj` and `sk_team`
  ([`security.go`](../../../apps/api/internal/api/security.go)), become PATs
  that the project and the team own: one token kind with an owner type, one
  hash, one verify path, and a prefix per owner type, so secret scanners tell
  the kinds apart.

**A client's scopes are its ceiling.** A CLI is a public client that asks for
scopes for the user who signed in, and a PAT is capped by its owner's rights
and the scopes it was minted with, so no layer goes on top. Today scopes cap
only project secrets (`project.read`, `project.write`) and a session token
carries no scope, so the ceiling needs two things:

- for the APIs applications serve, generating tokens with their scopes per
  [ADR 082 §5](../../adrs/082-oauth-and-oidc-server.md#5-protected-apis-and-scopes);
- for Zitadel's own API, checks that intersect a principal's roles with the
  token's scopes, which no issue tracks yet.

**One `principals` table underneath.** Users and principal clients each point
to a row with the id, the kind, the status, the owning team, the schema, the
attributes and the `subject`. Token issuance, introspection and authz then
resolve a `sub` in one lookup, and suspension sits in one place. `subject` is
a v4 import's legacy subject, immutable and unique per project, and `sub` is
`coalesce(subject, id)`. The API never shows the table.

## How it looks

Sketches of the shape, not schemas. The application and GitHub Actions are
the developer's, as code; Acme's Entra is data that Acme's admin writes
([Code or API](#code-or-api)).

An application with four clients, an API and an MCP server, a SAML config
and SCIM provisioning:

```json
{
  "name": "Shop",
  "slug": "shop",
  "clients": [
    { "slug": "web", "type": "confidential", "redirect_uris": ["https://shop.example.com/callback"] },
    { "slug": "ios", "type": "public", "redirect_uris": ["com.example.shop:/callback"] },
    { "slug": "deploy", "type": "confidential", "grant_types": ["client_credentials"] },
    { "slug": "assistant", "type": "confidential", "grant_types": ["client_credentials", "urn:ietf:params:oauth:grant-type:token-exchange"] }
  ],
  "apis": [
    { "slug": "orders", "identifier": "https://api.shop.example.com", "scopes": ["orders.read", "orders.write"] },
    { "slug": "mcp", "identifier": "https://shop.example.com/mcp", "scopes": ["orders.read"] }
  ],
  "saml": [{ "slug": "partners", "entity_id": "https://partners.shop.example.com", "acs_url": "https://partners.shop.example.com/saml/acs" }],
  "scim": [{ "slug": "crm", "endpoint": "https://crm.example.com/scim/v2", "token": "${{ CRM_SCIM_TOKEN }}" }]
}
```

The example has no `registration` block, because whether clients may
register themselves is a project setting in `oauth.json`
([ADR 082 §9](../../adrs/082-oauth-and-oidc-server.md#9-registration) and
[§12](../../adrs/082-oauth-and-oidc-server.md#12-what-a-developer-touches)),
not an application's.

`grant_types` keeps RFC 7591's name, since here a grant is what gives a
principal roles, and its values, so token exchange is
[RFC 8693 §2.1](https://www.rfc-editor.org/rfc/rfc8693#section-2.1)'s URN.
Those rights are not fields of the document: grants that ship beside it let
`deploy` release and let `assistant` read the catalog and delegate for the
shop's customers ([Principals](#principals)).

A customer's Entra, which Acme's admin sets up in the product, signing users
in and provisioning them under one subject:

```json
{
  "team": "acme",
  "slug": "entra",
  "domains": ["acme.com"],
  "oidc": [{ "slug": "sign-in", "issuer": "https://login.microsoftonline.com/<tenant-id>/v2.0", "client_id": "<client-id>", "client_secret": "<client-secret>" }],
  "scim": [{ "slug": "sync" }],
  "mappings": {
    "subject": { "sign-in": "oid", "sync": "externalId" },
    "user": {
      "sign-in": { "email": "email", "givenName": "given_name", "familyName": "family_name" },
      "sync": { "email": "emails[primary eq true].value", "givenName": "name.givenName", "familyName": "name.familyName" }
    }
  }
}
```

The developer's rules decided what it may hold, and the Entra preset filled
its mappings, one per config, since OIDC's `given_name` is SCIM's
`name.givenName`. The `<…>` values are Acme's own, which its admin enters in
the setup screen, and the API stores the secret without ever returning it.

GitHub Actions, deploying as the shop's `deploy` client without a secret:

```json
{
  "name": "GitHub Actions",
  "slug": "github-actions",
  "oidc_wif": [{ "slug": "actions", "issuer": "https://token.actions.githubusercontent.com", "audience": "https://auth.shop.example.com" }],
  "mappings": {
    "clients": [{ "when": { "repository": "acme/shop", "ref": "refs/heads/main" }, "client": "shop/deploy" }]
  }
}
```

The developer's own IdP, landing the company's staff in a team, and one
department in a second team by a group:

```json
{
  "name": "Google Workspace",
  "slug": "workspace",
  "domains": ["example.com"],
  "oidc": [{ "slug": "sign-in", "issuer": "https://accounts.google.com", "client_id": "<client-id>", "client_secret": "${{ GOOGLE_CLIENT_SECRET }}" }],
  "mappings": {
    "subject": { "sign-in": "sub" },
    "user": { "sign-in": { "email": "email", "givenName": "given_name", "familyName": "family_name" } },
    "teams": [
      { "team": "staff" },
      { "when": { "groups": "finance@example.com" }, "team": "finance" }
    ]
  }
}
```

An assistant's organization, vouching for its members by email. It links no
subject and verifies no domain, so it signs in only those who are in `staff`
already:

```json
{
  "name": "Claude",
  "slug": "claude",
  "assertions": [{ "slug": "auto-connect", "issuer": "https://identity.anthropic.com/issuers/<issuer-id>", "clients": ["https://claude.ai/oauth/mcp-oauth-client-metadata"] }],
  "mappings": {
    "user": { "auto-connect": { "email": "email" } },
    "teams": [{ "team": "staff" }]
  }
}
```

The token such an assertion buys is the client's for that user, as a
sign-in's would be, and what it may hold with nobody at a consent screen is
the application's and the project's policy to say
([ADR 082, amendment of 2026-12-04](../../adrs/082-oauth-and-oidc-server.md#amendment-2026-12-04-identity-assertions-at-the-platform-issuer)).

## One call

Each application and each connection is one document, and one call writes
it:

- **An application with every config it holds** is the body of
  `POST /applications`, which creates the application when its slug is free
  or revises it for its owner, as `POST /idps` does for a connection
  ([ADR 082 §3](../../adrs/082-oauth-and-oidc-server.md#3-applications)),
  so a writer never reads first to choose between create and update. No
  container comes first, as v4's project did, and a client, an API or a SAML
  config is a field of the document, not a call of its own. Only clients that
  register themselves arrive on their own.
- **A connection with its configs and mappings** is one document too, so
  Acme's Entra above signs users in and provisions them from one write.
- **Documents name each other by slug**, as the GitHub Actions connection
  names `shop/deploy`, so no call waits for an id that another returned.
- **A release ships them together.** Declared applications and connections
  are files in `.zitadel/`, and one `POST /releases/build` creates or revises
  them all in one transaction
  ([ADR 035](../../adrs/035-configuration-environments.md)), as it does for
  connections today: a project's setup lands whole or not at all.
- **The answer says what comes next**: each client's id, the issuer, and a
  registered client's secret, shown once.
- **Credentials follow
  [ADR 082 §3](../../adrs/082-oauth-and-oidc-server.md#3-applications).** A
  declared client authenticates with a public key in its file, or with a
  secret it names as a project variable, `${{ NAME }}`, which the developer
  sets and the server reads; the server never generates it. A registered
  confidential client gets its first secret from `POST /applications`, shown
  once and stored hashed. Credentials become a resource of their own later,
  with their own writer: a PAT or a secret written through the API, which a
  deploy never removes, so a rotation never revises the application.

**The console filters instead of adding nouns.** Applications hold many kinds
of configs, so the console gives the common ones lists of their own:
applications with a principal client, applications that delegate, APIs and
MCP servers, SAML and SCIM configs, third parties that registered. Each list
is a filter over applications, in the grammar the API and the CLI share
([ADR 064 §11](../../adrs/064-cli-resource-commands.md#11-one-filter-grammar-whatever-the-transport)),
so an agent finds the same applications, and every config is edited in the
application that holds it.

**The CLI makes the common case one command:**

```bash
zitadel application create shop --preset web --redirect-uri https://shop.example.com/callback
zitadel application create repricer --preset service --role catalog.write
```

- A preset fills a client's OAuth fields as a starting point, and the
  presets are those of
  [ADR 082 §3](../../adrs/082-oauth-and-oidc-server.md#3-applications): web,
  SPA or native, and service. Refresh tokens, token exchange, and client
  credentials for a web application's backend tasks are opt-in on top, as
  in v4, and `--file` takes a whole document instead. A client keeps the
  fields, never the preset, so registered, declared and imported clients
  share one shape. The presets ship beside the JSON Schemas, so the console
  offers the same ones and an agent can start from them.
- Where the developer can't tell which preset fits, the CLI and the console
  ask questions the developer can answer: do users sign in, where do they
  come back, does it work without a user. Without answers, as with `--json`
  or an agent, a client starts public with PKCE once public clients ship;
  until then it starts from the web preset.
- A command writes every file its task needs. `application create` turns the
  project's issuer on in `.zitadel/oauth.json` when it is off
  ([ADR 081 §7](../../adrs/081-customer-hosted-login-and-oidc-provider.md#7-what-the-scaffold-reserves)),
  and says so: no project step comes first. `auth-method sso enable` already
  writes a whole connection this way.
- It generates each new client's `client_id` and writes it into the file, so
  it shows the id before any deploy.
- It asks only for what it cannot default, such as a redirect URI, and its
  `--json` envelope carries the client ids, the issuer and the
  `next_commands`.

## Code or API

The release suits what the developer owns, and not what its customers own. A
B2B customer's Entra is set up by that customer's admin, in the product, long
after the release that shipped the product, so no repository can hold it.
Each resource takes one path, chosen by its owner, and the document and its
one call are the same on both
([ADR 082 §1](../../adrs/082-oauth-and-oidc-server.md#1-who-owns-what)).
[ADR 064 §1](../../adrs/064-cli-resource-commands.md#1-configuration-stays-declarative-runtime-resources-become-imperative)
left customer-owned connections to be decided on their merits; this is that
decision.

| | As code, in the release | Through the API |
| --- | --- | --- |
| Applications | The developer's own: web and mobile applications, backends, service accounts, agents | Team-owned applications, such as a customer's own integration, and third parties that registered |
| Connections | The developer's own: social providers, the company's IdP, its CI | Each B2B customer's SSO and SCIM, which the customer's admin sets up |
| Credentials | A client's public key, or a secret it names from the project's variables | PATs and the secrets the server mints |
| Grants | The developer's own clients' rights | Users' and teams' roles, and the rights a customer gives its own staff and tools |
| Self-service rules | What a customer may set up and must map, and what its own integrations may get | — |

**Self-service splits in two.** The developer declares the rules once, as
code, and each customer's admin writes a connection within them:

- **The rules**: the protocols a customer may add, the user schema its users
  get and the properties they must have, the roles they start with, and
  whether a domain must be verified first. One deploy changes them for every
  customer.
- **The customer's connection**: its issuer or metadata, its credentials, its
  domains, and how its claims fill the properties the rules ask for. A preset
  per provider, such as Entra, Okta or Google Workspace, fills the mapping, as
  a preset fills a client.

**What keeps it safe**, since a customer writes it:

- A team's connection serves its team only. The users it creates are
  team-owned, as [hierarchy](hierarchy.md) has it for tenant-managed sources,
  and it signs in or links only that team's users, so no customer can claim
  another's email addresses and take over those accounts. Its team mapping
  names its own team and no other
  ([Where a connection's people land](#where-a-connections-people-land)).
- It answers only for domains the customer verified, which is also how
  sign-in finds it: a schema is code, and cannot list a connection made after
  the release.
- Its slug is the team's, `acme/entra`, as a client's is its application's,
  so a declared connection can never revise a customer's by sharing its slug.
- A secret the customer's admin enters is write-only and stored encrypted
  ([ADR 029](../../adrs/029-cryptography-secrets-and-key-lifecycle.md)); for
  a SCIM config, Zitadel mints the token and shows it once.
- `team_admin` gets the right to manage its team's connections, which only
  `project_admin` holds today
  ([permission catalog](system-permission-catalog.md)), and the setup screen
  calls the API with that admin's own session.

**A customer's own integration is an application its team owns**
([#1283](https://github.com/zitadel/nextgen/issues/1283) scenario 3),
written through the API, with a principal client. It mirrors a team's
connection:

- `team_admin` manages it, within rules the developer keeps as code: which
  APIs, scopes and roles a customer's integration may get, as the
  self-service rules do for connections.
- Its grants stay within the team's scope.
- Offboarding the team deactivates its applications.
- A deploy never touches it.

Keeping it out of the developer's applications keeps each of them one piece
of software, and offboarding simple.

**The developer builds no setup screen.** A product with a screen of its own
calls the API; any other embeds an element in its admin page, as it embeds
the login and ADR 082's connected-apps element. The element shows the
customer's admin the redirect URI or ACS URL to register upstream, takes the
metadata, verifies the domain, checks the mapping and runs a test sign-in.

**What code cannot do, and how the model copes:**

- **A deploy touches only what it declares.** It never revises or removes a
  team's connections or applications, a registered application, or a
  credential written through the API. A connection the developer manages for
  a customer, through the API or a Terraform provider, is read-only in that
  customer's setup screen, so every connection has one writer.
- **A customer's connection may name code, never the reverse.** It names the
  user schema whose properties it fills, and a release that removes or
  renames a property still in use fails its build, naming the connections.
- **Code is the same in every project it ships to; data is not.** Staging
  gets the applications and the rules from the release, but not the
  customers' connections, so it tests the rules with connections of its own.
- **A rule change reaches every customer with the next deploy**, which is why
  the rules are code. A connection the change leaves short, such as one that
  maps no property the rules now require, says so to its admin.

## Names

| Name | Means | Instead of | Why |
| --- | --- | --- | --- |
| **User** | A person who signs in | "human user", "identity" | Everyone's word |
| **Application** (decided, [#2785](https://github.com/zitadel/nextgen/issues/2785)) | Anything that uses Zitadel, agents and service accounts included | "App", v4's project, app and machine user; the glossary's `app_group` | Auth0, Okta, Entra and GitHub all say app or application |
| **Client** (decided, [#2785](https://github.com/zitadel/nextgen/issues/2785)) | A technical integration of an application: its credentials and at most one OAuth config; can be a principal | the glossary's `app`, the app kinds ADR 082 proposed | The protocol's word, which developers and agents already know |
| **API** | What an application serves: an identifier and scopes | "resource server", v4's API app | Auth0's word |
| **Connection** | Anything Zitadel trusts upstream, with its configs and mappings | "IdP", "provider", v4's identity providers | Auth0's and WorkOS's word. "Provider" already names Zitadel itself, the OIDC provider, and the server side of SCIM |
| **WIF config** | A connection's trust in the tokens workloads get from CI systems, clusters and clouds | keys and secrets stored in CI | The clouds' name: workload identity federation |
| **Mapping** | How claims, attributes and SCIM translate to and from user properties, which team a person joins, and which client a workload becomes | the IdP connection's `claim_mapping`, v4's actions for mapping | Says what it does |
| **Delegate** | The role to act for a user, named in `act`, which users and clients hold | v4's impersonation setting | RFC 8693's word |

## What changes

Measured against what the repo has today:

| Area | Today | With this model |
| --- | --- | --- |
| Glossary | `app` is one OIDC client or SAML SP; `app_group` (LOCKED) holds roles; `idp` is an upstream provider | `application` replaces `app`: the software, which holds its configs; one OIDC client is a client; `idp` becomes connection |
| Authz | Principal types `user`, `team`, `agent`, `sk_proj`, `sk_team`; `agent` is unused; team members are users; scopes cap only project secrets; only `project_admin` writes connections | A `client` principal type, which `agent` becomes, with grants and team memberships like a user's, and an owner; the event `actor_type` and the `*_by_type` enums drop `agent`, `service` is a client acting as itself, and a PAT's actor has its owner's kind (the contract still lists `agent` until the rename lands); delegate as a role, and act-as as a delegation; `sk_proj` and `sk_team` become PATs with an owner type; a client's scopes cap every token; `team_admin` manages its team's connections and applications |
| #2430 | Machines are users of a `service` or `agent` kind; a client is owned by an app, an identity or both; client methods sit in `x-auth-methods` | Machines are applications; every client belongs to an application (a self-registered one from its first request) and can be a principal itself; client methods move to the client, and `x-auth-methods` keeps sign-in methods. Its secret format, hashing, import rules and named credentials per client carry over, and its PATs gain an owner type; its client table loses the identity column |
| IdP connections | Project-level, one `protocol` block per connection: `oidc` for sign-in, and on the platform project `identity_assertion` | A connection holds several configs (OIDC, OAuth, WIF, SAML, SCIM) and the mappings between them; the developer's are declared, and a B2B customer's belongs to its team and is written through the API within the developer's rules |
| Team memberships | Written through the API or with a user's creation; a membership names no source | A connection's team mapping writes them too, and each names the connection that gave it, so it ends when the connection stops vouching |
| Identity assertions | An `identity_assertion` connection of the platform project trusts one issuer and maps its people into teams (`teams`), signing in existing members only; the operator's setting writes it, and no other project takes one ([ADR 082, amendment of 2026-12-04](../../adrs/082-oauth-and-oidc-server.md#amendment-2026-12-04-identity-assertions-at-the-platform-issuer)) | The same connection on any project whose issuer has an API, declared or written by a team's admin; the mapping takes rules (`when`) and may create people of verified domains |
| CLI | No application or OAuth command | `application create` writes an application with its clients and APIs from a preset, generates each new client's id, and turns the issuer on if it is off; `settings oauth enable` stays for turning the issuer on alone ([ADR 082 §12](../../adrs/082-oauth-and-oidc-server.md#12-what-a-developer-touches)) |
| v4 import | None | v4 projects become applications; v4 apps become clients, SAML configs or APIs, and keep their client ids (`<id>@<project>`); a v4 machine user becomes an application with a principal client, whose id is the v4 user id that APIs stored as `sub`, or which carries that id as its legacy `subject` ([Principals](#principals)); its PATs move onto that client |

Clients are a field of their application's document; a client that
registers itself is a record of its own, so a declared application and the
clients that reference it keep separate writers.
Tokens stay single-audience, and a consent is one record per user, client
and API, holding a set of scopes
([ADR 082 §8](../../adrs/082-oauth-and-oidc-server.md#8-consent)).

## Open questions

1. **Names.** Connection or Provider; what to call the configs, and a PAT
   that a client or a team owns. App or Application is settled as
   Application ([#2785](https://github.com/zitadel/nextgen/issues/2785)).
2. **Act-as policy.** Whether the switch that allows an operator's act-as
   sits on the project or the application, and which actions besides
   claiming a project only a person may take.
3. **Self-service rules.** Where they live: on the user schema, which already
   says how a kind of person signs in; as an operation policy on a team's
   connection writes, a template Zitadel defines and the release fills in
   ([ADR 066](../../adrs/066-operation-policies.md)); or in a file of their
   own. And whether a team may use a declared connection too, such as one
   Okta for several teams. Proposed 2026-12-04 for the second half: a
   declared connection maps people into teams by rule, so one Okta serves
   several teams through one rule per team
   ([Where a connection's people land](#where-a-connections-people-land)).
4. **Identity links.** Whether a link keys on the connection or on one of its
   configs, when a connection holds two OIDC configs for different issuers.
5. **Where sign-in offers connections.** Today a user schema lists its
   connections (`x-auth-methods.sso.providers`); with several configs per
   connection, the list may name configs, or the application may choose. A
   team's connection is data no schema can list, so sign-in finds it by
   verified domain.
6. **Agents that must be users.** APIs that accept only user tokens, and
   Entra's agent paired one to one with a user account, which a connection
   could map to a user. Answered 2026-11-25: such an agent gets a linked
   user, one to one, owned by the client's owner
   ([Applications](#applications)).
7. **When a mapped membership ends.** A sign-in or an assertion shows a
   person's claims only when they come by, so a rule that stops matching is
   seen late; SCIM says so at once. Whether a membership from a mapping
   lapses when it has not been confirmed for some time, and who sets that
   time.
8. **A role inside the team.** A membership carries no role today. Whether a
   mapping should be able to make someone the team's admin, by a claim, or
   whether a second team with its own grants is always enough.
9. **Consent on an assertion.** Nobody is at a consent screen when a client
   presents an assertion. Whether the connection's owner answers for its
   people, up to a ceiling of scopes the mapping names, or each person
   answers once and the assertion only spares them the sign-in.

## Prior art

- **Auth0**: machine-to-machine applications are principals (`sub` is
  `<client_id>@clients`); an application can carry a SAML add-on beside its
  OAuth settings; connections.
- **Okta**: app integrations that carry sign-on and provisioning together.
- **Auth0 self-service SSO**: the developer's self-service profile sets the
  providers a customer may use and the user attributes it must provide, and a
  ticket lets the customer's admin create the connection, with SCIM and a
  DNS-verified domain: the developer's rules and the customer's connection.
- **WorkOS Admin Portal**: a hosted page where a customer's IT admin sets up
  SSO and directory sync, and maps directory attributes onto ones the
  developer defined.
- **Google Cloud**: workload identity pools hold several providers with
  attribute mappings and conditions, which is the shape of a connection with
  WIF configs.
- **Microsoft Entra**: federated credentials on an app registration, and the
  on-behalf-of flow for delegation.
- **Microsoft Entra Agent ID**: an agent identity is a service principal made
  from a blueprint, which holds the credentials. It gets tokens as itself, or
  user tokens that name it as the actor, and an optional user account, paired
  one to one, serves systems that accept only users.
- **MCP authorization**: an MCP server is an OAuth protected resource, and
  its clients register themselves, which is an application's API plus the
  project's dynamic registration (ADR 082 §9).
- **Zitadel v4**: token exchange with impersonation, which a security setting
  has to allow.
- **Grafana**: a service account owns its tokens, so a data source keeps
  working when the person who set it up leaves.
- **GitHub**: each kind of token has its own prefix, such as `ghp_` and
  `ghs_`, so secret scanning tells them apart.
- **Keycloak**, as a warning: a client with service accounts enabled gets a
  hidden user that holds its roles. Here the client is the principal.
- **Auth0's Deploy CLI**, as a warning: code and dashboard edits share a
  tenant, so a deploy deletes what its files lack only when
  `AUTH0_ALLOW_DELETE` is set. Here every resource has one writer, so a
  deploy holds nothing of a customer's to delete.
