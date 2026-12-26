# Team Connections

> **Status:** Planning notes  
> **Area:** builds on areas 1 to 4 (see [`README.md`](README.md))  
> **Epic:** Enterprise SSO
> ([#3354](https://github.com/zitadel/nextgen/issues/3354)), design ticket
> [#3408](https://github.com/zitadel/nextgen/issues/3408)  
> **Decisions:** [ADR 102](../../adrs/102-team-connections.md). This page
> explains the model and the reasons. The ADR holds the rules. If the two
> disagree, the ADR is right.
>
> **Amended 2026-12-24:** stored login flows are retired
> ([ADR 104 §10](../../adrs/104-sign-in-calls-from-a-browser.md#10-stored-flows-end)).
> There is no step to switch on and no `hint.team_id` any more. The switch in
> the user schema stays, and the app has to name the Team when it starts a
> sign-in ([ADR 102, amendment](../../adrs/102-team-connections.md#amendment-2026-12-24-no-stored-flows)).
> Read "flow" below as one sign-in or sign-up. The table of today's code at the
> end describes the server before that change.

A developer builds an app with Zitadel and sells it to companies. Each
company wants its employees to sign in with their work account. Team
connections make this possible. Each customer gets its own identity provider,
and a person who signs up through that provider joins the customer's Team.

You do not need the other IdP notes to read this page. It starts with the
words, tells the story of two customers, and then goes through the
configuration, the sign-in and the limits.

## The words

| Word | Meaning |
| --- | --- |
| Project | A tenant in Zitadel: the developer's app with its users, Teams, connections and flows. |
| Team | A group of users inside a Project. In the app's Project, a Team stands for one customer of the app, such as Acme. |
| Provider | The system where a company keeps its accounts, such as Okta or Entra ID. Also called identity provider or IdP. |
| Connection | Tells Zitadel how to talk to one provider. It has a slug: a short name that schemas and steps use to point to it. |
| Project connection | A connection for the whole Project. This is the only kind that exists today. "Sign in with Google" is one. It is a config file under `.zitadel/connections/`. |
| Team connection | A connection that belongs to exactly one Team. This is new. It is written through the API and is not in the config folder. |
| Flow definition | A config file that describes the steps of a sign-in or a registration. A Project can have several, and the server picks one for each visitor. |
| Flow | One sign-in or registration of one visitor, step by step. The app starts it with `POST /projects/{project_id}/flows`. |
| Team context | The Team that the app names when it starts a sign-in. |
| Enterprise SSO | The product name for sign-in through team connections. No field and no resource carries this name. |
| Release | A fixed set of config versions. `zitadel deploy` builds a release and makes it live. |
| Platform project | Zitadel's own Project. It holds the accounts and Teams of the developers who own other Projects. `zitadel start` and the hosted cloud create one. |

The [glossary](../glossary.md) has the house definitions of these words.

## The story

A developer runs a planning app. Two companies use it: Acme and Globex. In
Zitadel each of them is a Team in the app's Project. In the app each of them
has a workspace.

Acme keeps its accounts in Okta. Acme wants its employees to sign in to the
app with their Okta account.

**The developer prepares the app once.** A Project Admin turns on two
switches, one in the user schema and one on a step of the login flow, and
deploys. The developer changes the app so that it tells Zitadel which
workspace a visitor has opened. This is done once, for all customers.

**The Project Admin connects Acme.** Acme's IT admin registers the redirect
URI at Okta and hands over the client id and secret. The Project Admin
creates one connection for Acme's Okta with the CLI. The connection names
the Acme Team. Nothing is deployed.

**Maya signs in.** Maya works at Acme. She opens Acme's workspace. The login
page shows the usual sign-in methods and one more button: "Acme Okta". She
signs in at Okta. It is her first visit, so Zitadel creates her user and adds
her to the Acme Team. On her next visit she reaches the same account.

**Globex comes next.** The Project Admin creates a second connection, for
Globex's provider. The app does not change, and nothing is deployed. Acme's workspace
shows Acme's provider, and Globex's workspace shows Globex's.

**Bob works with both.** Bob registered through Acme's provider. Later he
opens Globex's workspace and signs in at Globex's provider with the same
email. Zitadel does not create a second account. It also does not connect
Bob's account to Globex's provider, and it does not add him to the Globex
Team. A Project Admin can add Bob to the Globex Team by hand. Bob still signs
in from Acme's page.

## What is missing today

- A connection belongs to the whole Project. A user schema lists slugs in
  `x-auth-methods.sso.providers`. An SSO step lists slugs in `sso_providers`,
  at most 20 per step. So a Project cannot show Acme's provider to Acme's
  people only.
- A person who signs in through a provider for the first time becomes a user
  with no Team. So Maya would not join the Acme Team.
- The app can already send `hint.team_id` when it starts a flow. Today it
  only picks the flow definition. The server does not store it on the flow.
- A connection has no field to switch it off for sign-in. It cannot be deleted either
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).

[ADR 081](../../adrs/081-customer-hosted-login-and-oidc-provider.md) §11
already describes the mechanism: the engine adds the connections of the
request's Team to a step. It leaves the connection and the field on the step
to the IdP design. ADR 102 decides both.

## How it is configured

The schema drafts in [`schemas/`](schemas/) do not have these fields yet. The
API contract story adds them
([#3674](https://github.com/zitadel/nextgen/issues/3674)).

### The connection names the Team

```http
POST /projects/<id of the app's Project>/connections HTTP/1.1

{
  "connection": {
    "slug": "acme-okta",
    "protocol": "oidc",
    "display_name": "Acme Okta",
    "team_id": "<id of the Acme Team>",   // new: makes it a team connection
    "enabled": true,                      // new: required, there is no default
    "oidc": {
      "issuer": "https://acme.okta.com",
      "client_id": "0oa1b2c3d4",
      "scopes": ["openid", "profile", "email"]
    }
    // The other fields are the same as for any connection, see area 1.
  },
  "client_secret": "<secret from Acme's Okta>" // new: beside the document; the name of the field is open
}
```

A connection with a `team_id` is a team connection. A connection without one
is a project connection. The document has the same fields for both, as
[area 1](1-resource-model.md) describes, except for `team_id`, `enabled` and
the client secret. The
two kinds differ in how they are written:

| | Project connection | Team connection |
| --- | --- | --- |
| Where it lives | A file in `.zitadel/connections/` | On the server only |
| Who writes it | `zitadel deploy` | `POST /projects/{project_id}/connections`, the call behind `zitadel connection create` |
| Which revision a sign-in uses | The one the live release holds | The newest one |
| The provider's client secret | A project variable that the file names | Sent with the write, stored beside the connection |

The `team_id` decides the kind. There is no other flag. The server refuses a
team connection in a release: `buildRelease` refuses a connection document
that has a `team_id`, and `createRelease` refuses a revision of a team
connection. `zitadel deploy` refuses such a file before it sends it, and
also a file whose slug a team connection already holds.

The server checks at the write that the Team exists in the Project and is
active. The write needs the same role as today, `editor` on the Project.

### Why a team connection is not a file

Applications already work in these two ways
([ADR 082](../../adrs/082-oauth-and-oidc-server.md) §3). The developer's own
applications are files in a release. A customer's application is written
through the API and is in no release. A team connection is the same case: it
belongs to one customer, not to the developer's configuration.

- **The customer's admin comes later.** In the first iteration the developer
  sets the connection up for the customer. A later iteration lets the
  customer's admin do it. That person can call an API. They can never change
  the developer's config folder or make a deployment.
- **A new customer needs no deployment.** A file gets into a release only
  with a deployment. As a file, each new customer would need one.
- **A release holds at most 50 resources.** As a file, each team connection
  would count, so a Project could have fewer than 50 customers with SSO.
- **A config rollback stays harmless.** As a file, a rollback would switch a
  retired connection on again.

The price: a team connection has no pull request and no `deploy --dry-run`
preview. `zitadel connection list` and the Console show it. A development Project
and a production Project each get their own team connections, each created by
its own call.

### The secret of a team connection

A project connection names a project variable for its client secret, and
`zitadel variable set` stores the value. A deployment then freezes the
project's variables, and a sign-in reads the secret from that frozen set
([area 1, Secrets and Environments](1-resource-model.md#secrets-and-environments)).

This does not work for a team connection. It can be written after the last
deployment, and then the live deployment does not see its variable. So the
write carries the secret:

- The server stores it encrypted with the project's `secret` key, beside the
  connection. It never returns it.
- The secret is not part of the connection document. No revision holds it.
  The document of a team connection has no `oidc.client_secret`, and the
  server refuses one.
- The first write must carry the secret, and so must a write that changes
  `client_id` or an endpoint of the `oidc` block. A revision may change the
  endpoints, and the server sends the secret to `token_endpoint`. Without
  this rule, a write could point it at another host and receive the stored
  secret.
- A later write with a secret replaces the stored one. A write without one
  keeps it. So switching a connection off does not need the secret again.
- A team connection holds no reference to a project variable. Its
  `client_id` is written out, and the server refuses a reference there.
- `publishConnection` gets the mark `x-zitadel-takes-secret`, as ADR 094 §5 asks for
  an operation whose body holds a secret. The mark is on the operation, so
  it also holds for a write of a project connection.
- A sign-in that is in flight while the secret or the `client_id` is
  replaced can fail at the callback. The attempt keeps its revision, but the
  secret is not stored per revision.
- The stored secret stays until the connection can be deleted (#1013).
- The secret is the same for every origin of the Project.

A registered application gets a secret that the server generates and keeps
as a hash. That is not possible here: the provider issues the secret, and the
server must send it to the provider.

The secret is a field of the request body beside the `connection` document, because
the server returns that document and stores it in every revision. The name
of the field is open. The API contract story decides it.

### `team_id` never changes

The `team_id` is fixed from the first write. A later revision cannot add
it, change it or remove it. The reason is what the connection leaves behind.
Each person who registered through it has an identity link to this connection
and a membership of this Team. Pointing the connection to another Team would
leave these people in the old Team while new people join another one. The
fields `protocol`, `subject_claim` and `oidc.issuer` are fixed for the same
kind of reason.

About the name: ADR 024 allows the name `team_id` only where a resource
relates to a Team through membership. A connection has one relation to a
Team, and that relation creates memberships. So the name fits.

A slug is still unique in the whole Project. A team connection and a project
connection cannot share one. The developer chooses the slug, not the
customer. The customer sees it only in the callback URL that they register
at their provider
([area 3, Callback URI](3-social-login-flow.md#callback-uri)). A slug that
names the Team and the provider avoids a clash: `acme-okta` for Acme, and
`globex-okta` when Globex also uses Okta.

### Two switches offer it

The user schema says which sign-in methods its users may use. The flow says
which ones a step shows. This split comes from ADR 070, and team connections
keep it. Each side gets one switch:

```jsonc
// user schema
"x-auth-methods": {
  "password": { "enabled": true },
  "sso": {
    "enabled": true,
    "providers": ["google"],      // project connections, by slug, as today
    "team_connections": true      // new
  }
}
```

```jsonc
// a step of the login flow
"sso_providers": ["google"],      // project connections, by slug, as today
"sso_team_connection": true       // new
```

The Team's provider is offered only when both switches are on.

The lists and the switches add up. In this example, every visitor sees
"Google", because `google` is a project connection in both lists. A visitor
who comes from a Team's page also sees the provider of that Team. The switch
does not replace the lists. A step can show project connections only, the
Team's provider only, or both.

Why switches and not slugs? A step takes at most 20 slugs. And with slugs,
every new customer would need a change of the schema and of the flow. With
the switches, a new customer needs one connection and no change of the
config.

A team connection is never listed by slug. Its slug in `providers` or in
`sso_providers` would have no effect, so it is always a mistake. `deploy`
stops with a validation error and names the slug.

The schema rule of
[area 2](2-auth-method-selection.md#providers-and-enabled-must-agree) changes
a little. With `sso.enabled: true`, the `sso` entry has a non-empty
`providers`, or `team_connections: true`, or both. With `sso.enabled: false`
it has neither:

| `sso.enabled` | `providers` | `team_connections` | Result |
| --- | --- | --- | --- |
| `true` | `["google"]` | not set or `false` | Valid. Project connections only. |
| `true` | not set | `true` | Valid. Team connections only. |
| `true` | `["google"]` | `true` | Valid. Both. |
| `true` | not set | not set or `false` | Error. SSO is on, but nothing is allowed. |
| `false` | not set | not set | Valid. SSO is off. |

With `sso.enabled: false`, a schema that still carries `providers` or
`team_connections` is an error.

That note argues that a missing list must not mean "every connection is
allowed". This still holds, because each schema turns the switch on itself.

For the checks on a step, the switch counts as if the step listed a provider.
For example, a step with the switch must say where the flow goes after an SSO
sign-in (`transitions.sso_authenticated`), the same as a step with
`sso_providers`.

ADR 081 §11 spoke of a "source" field on the step. There is only one source,
so a boolean is enough.

### The app names the Team

When the app starts a sign-in, it tells Zitadel which Team the visitor is
with:

```jsonc
// POST /projects/{project_id}/flows, other fields left out
{ "hint": { "team_id": "<id of the Acme Team>" } }
```

This Team is the Team context. The server stores it on the flow and uses it
for every step.

An app that starts the sign-in at the OIDC `/authorize` endpoint cannot name
the Team yet. The authorization request carries no Team today. This is an
open question of the ADR.

## What happens at sign-in

```mermaid
sequenceDiagram
    actor Maya
    participant App as App (Acme's workspace)
    participant Zitadel
    participant Okta as Acme's Okta
    Maya->>App: Open Acme's workspace
    App->>Zitadel: POST /projects/{project_id}/flows with hint.team_id = Acme
    Note over Zitadel: Store the Team context on the flow.<br/>Look up Acme's enabled connection.
    Zitadel-->>App: Step with the usual methods and "Acme Okta"
    Maya->>Zitadel: Choose "Acme Okta"
    Note over Zitadel: Refuse if the connection's Team<br/>is not the Team context of the flow.
    Zitadel-->>Maya: Redirect to Okta
    Maya->>Okta: Sign in
    Okta-->>Zitadel: Callback with Maya's identity
    alt Maya is new
        Note over Zitadel: One transaction: user, identity link,<br/>membership of the connection's Team
    else Maya signed in before
        Note over Zitadel: Same account. No membership is written.
    end
    Zitadel-->>App: Maya is signed in
```

### When the button is shown

The step shows the Team's provider when all of this is true:

- The flow has a Team context.
- That Team exists in the Project and is active.
- The Team has an enabled connection.
- The switch in the user's schema is on, and the switch on the step is on.

Otherwise the step comes without the button. The usual sign-in methods of
the flow definition are still there.

One more case removes the button, as it does today for every provider: a
sign-in through the provider has just run into an existing account.

The step never says why the button is missing. The answer is the same when
the Team is unknown, when it is deactivated, when it has no connection, and
when its connection is switched off. If the answers were different, anybody
could send Team ids and learn which Teams exist and which ones have a
provider.

A step whose only input is the switch is valid. When there is nothing to
offer, the engine returns the step without a button. The engine can already
do this: it returns a step with no fields, no actions and no providers, and
it removes a provider button after a sign-in through that provider ran into
an existing account. So a Team can have a page with SSO only, through its own
flow definition. While that Team's connection is off, the page has nothing to
click. This is why `deploy` warns about such a step.

### The Team context is a hint, not a proof

The hint comes from the app's page. Anybody can send any Team id. So the hint
only chooses what the page shows. It proves nothing about the person, and it
gives nobody access. The
[flow engine guide](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/docs/design/flowengine/flow-engine-guide.md) says the same about
all audience hints: they are routing suggestions, not a security boundary.

Two things decide what a person can reach. The first is the provider: only
Acme's people can sign in at Acme's Okta. The second is the rule on
registration, see
[Why a registration can be refused](#why-a-registration-can-be-refused).

The server refuses to start a team connection when the connection's Team is
not the Team context of the flow, or when the flow has no Team context. This
check only keeps the two in line. It is not what protects a Team.

### What the page shows next to the Team's provider

The Team's provider appears next to the usual sign-in methods of the flow
definition. There is no flag to inherit or override these methods. To show
less on a Team's page, the Project Admin writes a flow definition for that
Team (`audience.team_ids`).

Two details of how a flow definition is chosen matter here:

- The choice does not look at the Team's status. A definition that names a
  Team id is also chosen when that Team is deactivated.
- An app's flow definition wins over a Team's. A sign-in for an authorization
  request carries the application of its client, when the client belongs to
  one. So a Team cannot show less than the page of such an app.

### Who gets a membership

| What the person does | What Zitadel writes |
| --- | --- |
| Registers through the team connection | The user, the identity link and an active membership of the connection's Team, in one transaction. The Team owns the user. |
| Signs in again through the team connection | Nothing new. The person reaches the same account. |
| Registers with a password or through a project connection, also on a Team's page | The user. No membership. |
| Signs in through a team connection with an email that already has an account | Nothing. See [An email that already has an account](#an-email-that-already-has-an-account). |

The Team always comes from the connection, never from the Team context. Say
the app sends Globex as the Team context while a person registers through
Acme's connection. The server refuses to start that connection. In no case
does the person join Globex.

A returning sign-in writes no membership. So a member that a Project Admin
removed stays removed. This holds as long as the user exists. If the user is
deleted, the next sign-in through the connection is a new registration, and
the person joins the Team again. To keep a person out, block them at the
provider.

The user and the membership are written the same way as `POST /projects/{project_id}/users` with
`lifecycle_owner_team_id` writes them. That endpoint checks the role of the caller. Here
there is no caller, so the rule on registration takes the place of that
check.

**A membership alone gives no permission in Zitadel.** A member cannot read
or change the Team, its members or other users. Reading a Team needs the
`viewer` role on the Project, and changing its members needs `admin`
(ADR 094 §7). A member gets a role only when the Team owns a Project or has a
role on one, see
[Why a registration can be refused](#why-a-registration-can-be-refused). What
a membership allows inside the app is the app's decision. A person who
registers with a password or through a project connection has even less: no
Team and no role.

**The user is team-owned.** ADR 024 says that "enterprise directory/SCIM
provisioning for one customer tenant normally creates team-owned users". Its
lifecycle table lists "JIT provisioning" as a typical source of a team-owned
user. [ADR 060](../../adrs/060-session-team-lifecycle-join.md) reads this as
covering that tenant's SSO too. A sign-up through a team connection is such a
case. So the connection's Team is the lifecycle owner of the user. Since
2026-12-08 the server can write this (`lifecycle_owner_team_id` on
`POST /projects/{project_id}/users`), and the same write gives the active membership.

Team-owned means three things:

- Deactivating the Team deactivates the user, and ends the memberships of the
  user in every Team. A deactivation is final. Today it does not end the
  sessions of the user, and a sign-in does not check the status of the user
  ([#553](https://github.com/zitadel/nextgen/issues/553)).
- The user shows up under the Team filter of the session list, because
  ADR 060 links a session to a Team through the lifecycle owner.
- A property marked `x-unique: "team"` is unique inside the Team, at sign-up
  and with `PATCH`.

Two things are open:

- ADR 094 §7 lists conditions for deactivating a Team that owns users, and
  they are not met yet. One is the cost: the deactivation reads the owned
  users in pages of 100, with a statement per user, and writes one event per
  user and per removed membership, all in one transaction. A
  team connection is the first thing that creates team-owned users in large
  numbers.
- ADR 024 leaves open what removing an owned user from the owning Team does,
  and no operation changes the owner of a user. So a member that a Project
  Admin removes stays owned by the Team, and can still sign in through the
  connection.

"Directory" in the quote is the company's user directory, such as Entra ID
or Okta. Through SCIM, a directory creates and removes users in an app by
itself. The server has no SCIM today, and ADR 102 changes nothing about that
case.

This is also one more way to a membership, next to the two that ADR 094 §7
lists. This is why ADR 102 amends ADR 094 §7.

## Who can join a Team

The provider decides.

- A company provider, such as Acme's Okta or Entra ID, lets in Acme's people
  only. So only Acme's people join the Acme Team.
- A public provider lets in anyone with an account. As a team connection, it
  lets anyone join the Team. The exception is a client at the provider that
  is limited, for example a Google client limited to one Workspace.

Zitadel has no field that limits the sign-in through a connection to an
email domain or to a claim value. This is how the model works, not a defect. Who can sign in is
limited at the provider. The epic asks the CLI to say so before the
connection is created: "Anyone Acme allows to use this app can join the Acme Team when
they register." The docs guide
([#3422](https://github.com/zitadel/nextgen/issues/3422)) explains it too.

A Team's page can still offer Google or GitHub as project connections. A
person who registers with one of them is not added to the Team.

## Why a registration can be refused

Membership of a Team can give more than a place in a member list. When a Team
owns a Project, or has a viewer, editor or admin role on one, that ownership
or role goes to every member of the Team (ADR 094 §7).

Compare two Teams:

- **Acme** is a customer Team. It owns no Project and has no role on one. A
  new member of Acme can use the app, and nothing more.
- **The developer's own Team** owns the app's Project. A new member of this
  Team can manage the Project.

A team connection adds members without an admin in between. For Acme this is
what we want. For the developer's Team it would hand the Project to anyone
that the provider lets in.

So the rule is: a new person cannot register through a team connection when
its Team owns a Project or has a role on one. No user is created.

- The rule is checked when the user is created, in the same transaction as
  the membership. The Team must be active at that moment.
- The rule only stops new registrations. The connection can still be
  written, and a returning sign-in still works.
- A grant that only gives a Team access to an app does not exist in the API
  today. So it is not part of the rule.

### With and without a platform project

On a server with a platform project, only Teams of the platform project can
own a Project or get a role on one. A customer Team such as Acme lives in the
app's Project. So the rule never stops a customer Team there.

A server has no platform project when it runs without
`platform.bootstrap_project` and without `platform.project_id`
([configuration](../../quick-start/configuration.md#platform)). `zitadel
start` and the hosted cloud set `platform.bootstrap_project`. A server
started by hand or with the docker compose file has none, unless it is
configured.

Without a platform project, a customer Team can get a role on a Project. Two
things follow:

- From then on, nobody new can register through its team connection.
- The people who registered before now have that role. This is accepted in
  the first iteration. The admin who gives the role accepts the members of
  the Team. ADR 094 §7 says the same for a Team of another project: that
  project chooses its members. Here the provider chose them.

### The platform project accepts no team connection

The server refuses to write a team connection in the platform project. The
reason is how a claim picks a Team. A claim is the step where a developer
takes over a Project. Developers are users of the platform project, and the
claim attaches the Project to one of their Teams there
([glossary](../glossary.md)).

1. A user who already has a Team membership gets no personal Team.
2. A claim attaches the claimed Project to the Team of the user's earliest
   membership.
3. Say a person registers through a team connection of a developer Team.
   They get no personal Team.
4. A Project they claim later goes to that developer Team. So it goes to
   everybody who registered through the same connection.

ADR 094 §5 already lets only operators change the sign-in configuration of
the platform project. ADR 098 and ADR 099 (both proposed) call them platform
admins.

## An email that already has an account

Email is unique in the whole Project (`x-unique: "project"` in the default
schema, enforced as ADR 008 and ADR 058 describe). Team connections do not
change this.

Say a person signs in through a team connection, and their email already has
an account. Then they get no identity link and no membership. The sign-in
ends in the existing `user_already_exists` outcome.

This is Bob's case. A Project Admin can add Bob to the Globex Team by hand
([#1430](https://github.com/zitadel/nextgen/issues/1430)). This has a cost:

- Bob can only sign in through Acme's provider. So whoever controls Acme's
  provider can sign in as a member of the Globex Team. The admin who adds Bob
  accepts this.
- Bob has to start on Acme's page, because Globex's page does not offer
  Acme's connection.

Why not link the accounts when the verified email matches? Because the
customer runs the provider. A provider that sends somebody else's email
would take over that person's account.

Product confirmed this rule for the first iteration
([comment](https://github.com/zitadel/nextgen/issues/3354#issuecomment-7274798714)).
"Existing-account linking" is a follow-up. There, the person first proves
that the existing account is theirs.

The Team context also does not make it possible to sign in with an
identifier that is unique only inside a Team. ADR 058 keeps that under
"Revisit later".

## Switching a connection off and replacing a provider

### The `enabled` field

`enabled: false` switches one team connection off. Nobody can start a
registration or a sign-in through it. Other Teams are not affected.

The field is valid only on a team connection, and there it is required:
every write states `true` or `false`, and the server refuses a write that
leaves it out. The server rejects the field on a project connection.
`id_jag.enabled` is another field and does not change. A project connection
is switched off as today: remove its slug from the schema and from the flow.

A change of `enabled` is a new revision of the connection, written with
`POST /projects/{project_id}/connections`. It takes effect at once, for every sign-in that starts after
the write. No deployment is needed.

Before this change, the IdP notes said two things about such a field:

- An `enabled` field is "Not planned", because a connection that no schema
  lists is already unused
  ([area 1, Deferred and cut fields](1-resource-model.md#deferred-and-cut-fields)).
  This does not work for a team connection: no schema lists it, so there is
  no slug to remove.
- A disable for emergencies must not be a configuration field, because it
  must work in seconds and a config rollback must not undo it
  ([area 1, Open Points](1-resource-model.md#open-points)). `enabled` on a
  team connection is not a configuration field. It is written through the
  API, and a rollback does not touch it. For a project connection this
  question stays open. The notes call it "imperative runtime disable".

A connection cannot be deleted yet (#1013). So `enabled: false` is also the
way to retire a team connection.

### One enabled connection per Team

A Team may have several connections, for example an old one that is switched
off. At most one of them is enabled. The server refuses a write that would
give a Team a second enabled connection. Product agreed to this for the first
iteration. Several enabled connections per Team is postponed, not rejected.

### No release holds a team connection

A release holds one revision of each resource it contains: schemas, flow
definitions, project connections and more. A team connection is in no
release. A sign-in looks up the Team's enabled connection on the server and
takes its newest revision. Four things follow.

**The release still decides whether the button can show.** The two switches
are in the user schema and in the flow definition, and a release holds both.
With a switch off, no team connection is offered, whatever is stored.

**Every origin of the Project sees the same team connections.** A Project
can serve two releases on two origins. Both find the same connection for
Acme.

**A config rollback does not change a team connection.** It can only bring
back an older schema or flow definition, and with it an older state of the
two switches.

**A provider change is two writes.** The old connection is switched off
first, then the new one is switched on. Between the two writes, the Team's
page shows no provider of the Team.

A sign-in that started before a switch-off still finishes. The attempt keeps
the revision it started with
([area 1, Referencing by Slug](1-resource-model.md#referencing-by-slug)), and
`enabled` is not checked again at the callback. The rule on registration and
the status of the Team are checked later, when the user is created.

### What a provider change costs today

Say Acme moves from Okta to Entra ID. The Project Admin switches the old
connection off and creates a new one. New people can register. But Acme's
existing users are locked out:

- Their identity links point to the old connection.
- Their emails already have accounts, so the new connection gives them no
  link.
- Revising the old connection does not help. The issuer is fixed, and the
  new provider sends other subject ids.

"Existing-account linking" solves this later.

## A Team that is missing or deactivated

The server checks the Team when a team connection is written. The Team must
exist in the same Project and be active. Otherwise the write is refused.

A development Project and a production Project each have their own Teams and
their own connections. Product confirmed this
([comment](https://github.com/zitadel/nextgen/issues/3354#issuecomment-7274798714)).
Each team connection is created in its own Project, for a Team of that
Project. The shared config folder holds none of them, so the same folder is
deployed to both Projects without a change.

A Team can be deactivated after its connection was written. The connection
stays stored and is no longer offered, because the button needs a Team that
is active. `zitadel connection list` and the Console still show it.

Deactivation is final: a deactivated Team cannot be activated again. A new
Team needs a new connection. The users of the old connection are deactivated
with the Team, because the Team owns them.

## Limits of the first iteration

| Limit | Why | What helps |
| --- | --- | --- |
| Anyone can register an email that is not in use yet, also through a customer's provider. Acme's provider can register `ceo@globex.com` before the person at Globex does. That person then gets `user_already_exists`. | Email is unique per Project, and no field limits a connection to an email domain. | Nothing in the first iteration. |
| A person who already has an account, for example with a password, cannot move to the Team's connection. They do not join the Team through it. | An existing email gets no link and no membership. | An admin adds them to the Team by hand. Later: "Existing-account linking". |
| A person who works with two customers cannot use the second customer's provider. | The same. | The same. |
| A Team that changes its provider locks out its existing users. | See [What a provider change costs today](#what-a-provider-change-costs-today). | Later: "Existing-account linking". |
| Deactivating a Team is final, and it deactivates the users of its connection. | The Team owns these users, and a deactivated Team cannot be activated again. | A new Team and a new connection, for new people only. |
| A team connection is not in the config folder. It has no pull request and no `deploy --dry-run` preview. | It is written through the API, see [Why a team connection is not a file](#why-a-team-connection-is-not-a-file). | `zitadel connection list` and the Console show it. |
| A provider change is two writes. Between them, the Team's page shows no provider of the Team. | Only one connection per Team is enabled, and the server checks this at each write. | Do the two writes one after the other. |
| A Team's page with SSO only has nothing to click while its connection is off. | A step with only the switch is valid. | `deploy` warns about such a step. |
| A Team cannot show less than the page of an app that has its own flow definition. | An app's flow definition wins over a Team's. | None in this epic. |
| The conditions for deactivating a Team that owns users are still open. | ADR 094 §7 lists them. A team connection is the first thing that creates team-owned users in large numbers. | They have to be met before a customer with many users is deactivated. |
| A team connection has no `id_jag` block (Cross App Access). | Cross App Access finds its user by email in the whole Project, not in the Team. | A project connection with only an `id_jag` block, for the same provider. |
| A public provider as a team connection lets anyone with an account join the Team. | The provider decides who can sign in, see [Who can join a Team](#who-can-join-a-team). | A client that is limited at the provider, for example a Google client limited to one Workspace. |
| A deleted user who signs in again through the connection registers again and joins the Team again. | A deleted user is a new person for the server, see [Who gets a membership](#who-gets-a-membership). | Block the person at the provider. |
| A person whom an admin adds to a second Team still signs in through the first Team's provider. So whoever controls that provider can sign in as a member of the second Team. Deactivating the first Team deactivates the person and ends the membership of the second Team too. | See [An email that already has an account](#an-email-that-already-has-an-account). | None in this epic. The admin who adds the person accepts this. |
| A team connection works in one Project only. | A `team_id` belongs to one Project. | One connection per Project, each created by its own call. |
| A provider's secret is stored in two ways. | A project variable for a project connection, a stored secret for a team connection, see [The secret of a team connection](#the-secret-of-a-team-connection). | None in this epic. |
| A stored secret stays on the server after a switch-off and after the Team is deactivated. | A connection cannot be deleted yet. | Deletion, with #1013. |
| The platform project accepts no team connection. | See [The platform project accepts no team connection](#the-platform-project-accepts-no-team-connection). | Changing how a claim picks the Team, outside this epic. |
| On a server without a platform project, a role given to a Team goes to everybody who registered through its team connection. | See [With and without a platform project](#with-and-without-a-platform-project). | Configure a platform project. |

## Where the rules meet today's code

For the people who build the stories. Paths are relative to `apps/api`.

| Fact | Where |
| --- | --- |
| A first sign-in through a provider creates a user with no Team. | `CreateLinked` in `internal/service/flow_sso_identity_resolver.go` |
| `hint.team_id` only picks the flow definition, also for a deactivated Team. An app match scores above a Team match. | `audienceScore` in `internal/flowengine/entry_definition.go` |
| A sign-in for an authorization request carries the application of its client, when the client belongs to one. | `internal/api/flow.go` |
| The authorization request carries no Team. | `internal/oauth/authorize.go` |
| The fields of a connection that never change. | `IDPConnectionImmutableFieldsChanged` in `internal/domain/idp_connection.go` |
| A deactivated Team cannot be activated again. | `DeactivateTeam` in `internal/storage/dialect/postgres/team.go`. No service function reactivates a Team. |
| The engine returns a step without a provider button. | `buildStep` in `internal/flowengine/render.go` |
| A release holds one revision per resource. | `Pointers` of `Release` in `internal/domain/release.go` |
| A connection gets into a release when the deployment sends its file, or when a schema or a step names its slug. A release holds at most 50 resources. | `Build`, `autoPinReferences` and `maxReleasePointers` in `internal/service/release_build.go` |
| A sign-in finds a connection only through the release today. | `pinnedIDPConnection` in `internal/service/flow_sso_provider_resolver.go` |
| `POST /projects/{project_id}/connections` creates a connection, or a new revision when the slug exists. | `publishConnection` in `api/openapi/endpoints/connections/methods.yaml` |
| A deployment freezes the project's variables, and the callback reads the client secret from that set. | `resolveDeploymentVariableSet` in `internal/service/deployment_variables.go`, `resolveClientSecret` in `internal/service/flow_sso_callback.go` |
| An application is declared in a release or registered through the API. | `IsDeclared` in `internal/domain/application.go` |
| A user that a Team owns. | `CreateUserInput.LifecycleOwnerTeamID` in `internal/service/user.go` |
| `x-unique: "team"` at sign-up and with `PATCH`. | `CreateUser.AttributeTeamScope` and `NewPatchUser` in `internal/domain/user.go` |
| A Team that owns a Project. | `NewClaimTeamAssignment` in `internal/domain/authz.go` |
| A Team with a role on a Project. On a server with a platform project, only Teams of the platform project can get one. | `resolvePrincipalHome` in `internal/service/grant.go` |
| A user with a membership gets no personal Team. | `EnsurePersonalTeam` in `internal/service/personal_team.go` |
| A claim uses the Team of the earliest membership. | `GetPersonalTeamForUser`, `internal/service/claim.go` |
| Email is unique per Project in the default schema. | `packages/config/defaults/default-human-user.json` (path from the repo root) |

## What changes in the other notes

- Each IdP note has an amendment banner that points to ADR 102 and to this
  page.
- Small changes were made where a note said the opposite: the `enabled` row
  and the "imperative runtime disable" open point of
  [area 1](1-resource-model.md), the provider states and the `providers`
  rule of [area 2](2-auth-method-selection.md), and two table rows of the
  [README](README.md).
- The stories of the epic change the other parts of the notes (validator
  rules, failures table, CLI journey), see [Dependencies](#dependencies).

## Dependencies

Work that this design relies on but does not do. The stories of the epic own
it.

| Requirement | Owed By |
| :--- | :--- |
| The fields `team_id` and `enabled`, the two switches, a team connection document without `oidc.client_secret`, and the field for the secret in the request, in the API contract and in the schema drafts in [`schemas/`](schemas/). | [#3674](https://github.com/zitadel/nextgen/issues/3674) |
| The rules for a team connection at the write, its stored secret, and the lookup of the Team's connection at sign-in. | [#3414](https://github.com/zitadel/nextgen/issues/3414) |
| The Team context on the flow and the Team's provider on the step. | [#3415](https://github.com/zitadel/nextgen/issues/3415) |
| The membership at registration, and the refusal for a Team that owns a Project or has a role on one. | [#3416](https://github.com/zitadel/nextgen/issues/3416) |
| The validation of the two switches in the config, the refusal of a connection file with a `team_id`, and the scaffold. | [#3417](https://github.com/zitadel/nextgen/issues/3417) |
| Setting up, switching off and listing a team connection in the CLI, through the API. | [#3418](https://github.com/zitadel/nextgen/issues/3418), [#3419](https://github.com/zitadel/nextgen/issues/3419) |
| Passing the Team from the login component and the SDKs. | [#3420](https://github.com/zitadel/nextgen/issues/3420) |
| The guide for developers. | [#3422](https://github.com/zitadel/nextgen/issues/3422) |
| Status checks for a deactivated user at sign-in and on sessions. | [#553](https://github.com/zitadel/nextgen/issues/553) |
| The cost of deactivating a Team that owns many users, one of the conditions of ADR 094 §7. | [#4037](https://github.com/zitadel/nextgen/issues/4037) |
| "Existing-account linking". | A follow-up, outside this epic |

## Open Points

[ADR 102](../../adrs/102-team-connections.md#open-questions) holds the open
questions.

## Related

- [`README.md`](README.md) and areas
  [1](1-resource-model.md), [2](2-auth-method-selection.md),
  [3](3-social-login-flow.md) and [4](4-cli-provider-setup.md)
- [ADR 102](../../adrs/102-team-connections.md) (the decisions, the open
  questions and the rejected alternatives)
- [Glossary](../glossary.md) (team connection, team context)
- [ADR 081](../../adrs/081-customer-hosted-login-and-oidc-provider.md) §11
  (the engine adds the connections of the request's Team to a step)
- [ADR 024](../../adrs/024-user-team-lifecycle-ownership.md) (who owns a
  user's lifecycle) and
  [ADR 060](../../adrs/060-session-team-lifecycle-join.md) (the Team filter
  of the session list)
- [ADR 094](../../adrs/094-project-permission-model.md) §5 and §7 (the
  platform project's configuration, and what a Team membership gives)
- [ADR 070](../../adrs/070-cli-auth-method-toggles.md) (the schema says what
  is allowed, the flow says what is shown)
- [ADR 008](../../adrs/008-users-eav-store.md) and
  [ADR 058](../../adrs/058-user-identity-designation-and-references.md) §1
  (how a unique property is enforced)
- [ADR 035](../../adrs/035-configuration-environments.md) and
  [ADR 063](../../adrs/063-resource-revisions-fixed-id-and-revision-id.md)
  (releases and revisions)
- [ADR 054](../../adrs/054-customer-collaboration-grants.md) §1 and §2,
  [ADR 064](../../adrs/064-cli-resource-commands.md) §1,
  [ADR 082](../../adrs/082-oauth-and-oidc-server.md) §1 and §3 (declared
  and registered resources)
- [ADR 099](../../adrs/099-roles-at-every-level.md) (proposes the role on a
  Team that a customer's admin would need)
- [#1430](https://github.com/zitadel/nextgen/issues/1430),
  [#879](https://github.com/zitadel/nextgen/issues/879),
  [#1013](https://github.com/zitadel/nextgen/issues/1013)
