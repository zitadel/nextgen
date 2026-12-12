# Team Connections

> **Status:** Planning notes  
> **Area:** builds on areas 1 to 4 (see [`README.md`](README.md))  
> **Epic:** Enterprise SSO
> ([#3354](https://github.com/zitadel/nextgen/issues/3354)), design ticket
> [#3408](https://github.com/zitadel/nextgen/issues/3408)  
> **Decisions:** [ADR 101](../../adrs/101-team-connections.md). This page
> explains the model and the reasons. The ADR holds the rules. If the two
> disagree, the ADR is right.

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
| Connection | A config file under `.zitadel/idps/` that tells Zitadel how to talk to one provider. It has a slug: a short name that schemas and steps use to point to it. |
| Project connection | A connection for the whole Project. This is the only kind that exists today. "Sign in with Google" is one. |
| Team connection | A connection that belongs to exactly one Team. This is new. |
| Flow definition | A config file that describes the steps of a sign-in or a registration. A Project can have several, and the server picks one for each visitor. |
| Flow | One sign-in or registration of one visitor, step by step. The app starts it with `POST /flows`. |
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

**The Project Admin connects Acme.** They add one connection file for Acme's
Okta. The file names the Acme Team. Acme's IT admin registers the redirect
URI at Okta and hands over the client id and secret. The Project Admin
deploys.

**Maya signs in.** Maya works at Acme. She opens Acme's workspace. The login
page shows the usual sign-in methods and one more button: "Acme Okta". She
signs in at Okta. It is her first visit, so Zitadel creates her user and adds
her to the Acme Team. On her next visit she reaches the same account.

**Globex comes next.** The Project Admin adds a second connection file, for
Globex's provider, and deploys. The app does not change. Acme's workspace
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
- A connection has no field to switch it off. It cannot be deleted either
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).

[ADR 081](../../adrs/081-customer-hosted-login-and-oidc-provider.md) §11
already describes the mechanism: the engine adds the connections of the
request's Team to a step. It leaves the connection and the field on the step
to the IdP design. ADR 101 decides both.

## How it is configured

The schema drafts in [`schemas/`](schemas/) do not have these fields yet. The
API contract story adds them
([#3674](https://github.com/zitadel/nextgen/issues/3674)).

### The connection file names the Team

```jsonc
// .zitadel/idps/acme-okta.json
{
  "slug": "acme-okta",
  "protocol": "oidc",
  "display_name": "Acme Okta",
  "team_id": "<id of the Acme Team>",   // new: makes it a team connection
  "enabled": true,                      // new: optional, the default is true
  "oidc": {
    "issuer": "https://acme.okta.com",
    "client_id": "${{ ACME_OKTA_CLIENT_ID }}",
    "client_secret": "${{ ACME_OKTA_CLIENT_SECRET }}",
    "scopes": ["openid", "profile", "email"]
  }
  // The other fields are the same as for any connection, see area 1.
}
```

A connection with a `team_id` is a team connection. A connection without one
is a project connection. Everything else in the file works as
[area 1](1-resource-model.md) describes.

The `team_id` is fixed from the first publish. A later revision cannot add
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
connection cannot share one.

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
the switches, a new customer needs one connection file and a deployment.

A team connection is never listed by slug. Its slug in `providers` or in
`sso_providers` would have no effect, so it is always a mistake. `deploy`
stops with a validation error and names the slug.

The schema rule of
[area 2](2-auth-method-selection.md#providers-and-enabled-must-agree) changes
a little. With `sso.enabled: true`, the `sso` entry has a non-empty
`providers`, or `team_connections: true`, or both. With `sso.enabled: false`
it has neither. That note argues that a
missing list must not mean "every connection is allowed". This still holds,
because each schema turns the switch on itself.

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
// POST /flows, other fields left out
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
    App->>Zitadel: POST /flows with hint.team_id = Acme
    Note over Zitadel: Store the Team context on the flow.<br/>Look for Acme's enabled connection in the release.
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
- The release that serves the request has an enabled connection for that
  Team.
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
[flow engine guide](../flowengine/flow-engine-guide.md) says the same about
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
| Registers through the team connection | The user, the identity link and an active membership of the connection's Team, in one transaction. |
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

The user and the membership are written the same way as `POST /users` with
`team_id` writes them. That endpoint checks the role of the caller. Here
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

**The user is self-owned.** ADR 024 says that "enterprise directory/SCIM
provisioning for one customer tenant normally creates team-owned users". Its
lifecycle table lists "JIT provisioning" as a typical source of a team-owned
user. [ADR 060](../../adrs/060-session-team-lifecycle-join.md) reads this as
covering that tenant's SSO too. A sign-up through a team connection is such a
case, and it still gives a self-owned user. The server has no way today to
make a Team the owner of a user, and ADR 101 does not add one. This is why
ADR 101 amends ADR 024.

Self-owned means that the Team does not own the user's lifecycle.
Deactivating the Team does not deactivate the user. "Directory" in the quote
is the company's user directory, such as Entra ID or Okta. Through SCIM, a
directory creates and removes users in an app by itself. The server has no
SCIM today, and ADR 101 changes nothing about that case.

This is also one more way to a membership, next to the two that ADR 094 §7
lists. This is why ADR 101 amends ADR 094 §7.

## Who can join a Team

The provider decides.

- A company provider, such as Acme's Okta or Entra ID, lets in Acme's people
  only. So only Acme's people join the Acme Team.
- A public provider lets in anyone with an account. As a team connection, it
  lets anyone join the Team. The exception is a client at the provider that
  is limited, for example a Google client limited to one Workspace.

Zitadel has no field that limits a connection to an email domain or to a
claim value. This is how the model works, not a defect. Who can sign in is
limited at the provider. The epic asks the CLI to say so before a
deployment: "Anyone Acme allows to use this app can join the Acme Team when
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
  deployed, and a returning sign-in still works.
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

The server refuses to publish a team connection in the platform project. The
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
the platform project.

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

The field is valid only on a team connection. `deploy` and the server reject
it on a project connection. A project connection is switched off as today:
remove its slug from the schema and from the flow.

Before this change, the IdP notes said two things about such a field:

- An `enabled` field is "Not planned", because a connection that no schema
  lists is already unused
  ([area 1, Deferred and cut fields](1-resource-model.md#deferred-and-cut-fields)).
  This does not work for a team connection: no schema lists it, so there is
  no slug to remove.
- A disable for emergencies must not be a configuration field
  ([area 1, Open Points](1-resource-model.md#open-points)). This still
  holds. `enabled` is not the emergency switch. It takes effect only with a
  deployment, and a config rollback switches a retired connection on again.

So `enabled` is the planned way to retire or replace the provider of one
Team. A way to switch a connection off at once is still an open question, for
both kinds of connection. The notes call it "imperative runtime disable".

### One enabled connection per Team

A Team may have several connections, for example an old one that is switched
off. At most one of them is enabled in one release. The build of a release
refuses two. Product agreed to this for the first iteration. Several enabled
connections per Team is postponed, not rejected.

### The release decides what is live

A release holds one revision of each connection it contains. A sign-in looks
for the Team's enabled connection among the connections of the release that
serves the request. Three things follow.

**A provider change is one deployment.** The limit of one enabled connection
is checked inside one release, not at each single publish. So the old
connection goes off and the new one goes on in the same deployment.

**Each deployment sends every team connection file.** A project connection
is also added to a release when a schema or a step names its slug. A team
connection is never named that way. So it is in a release only when the
deployment sends its file.

**A removed file takes the connection out of the next release.** The
connection is then no longer offered. The connection and its identity links
stay on the server (#1013). What `deploy` does about a removed file is an
open question: accept it as a second way to switch off, warn, or ask for
`enabled: false` first.

A sign-in that started before a switch-off still finishes. The attempt keeps
the revision it started with
([area 1, Referencing by Slug](1-resource-model.md#referencing-by-slug)), and
`enabled` is not checked again at the callback. The rule on registration and
the status of the Team are checked later, when the user is created.

### What a provider change costs today

Say Acme moves from Okta to Entra ID. The Project Admin adds a new connection
and switches the old one off. New people can register. But Acme's existing
users are locked out:

- Their identity links point to the old connection.
- Their emails already have accounts, so the new connection gives them no
  link.
- Editing the old file does not help. The issuer is fixed, and the new
  provider sends other subject ids.

"Existing-account linking" solves this later.

A config rollback has a similar effect. It switches the retired connection on
again and the new one off. People who registered through the new one cannot
sign in until the next deployment.

## One config folder for several Projects

Publishing a team connection does not require its Team to exist. The server
does not check it.

The reason is how config folders are used. A development Project and a
production Project each have their own Teams and their own connections.
Product confirmed this
([comment](https://github.com/zitadel/nextgen/issues/3354#issuecomment-7274798714)).
One config folder serves both Projects. It holds the connections of all
Projects side by side, each with its own slug. So Acme's production
connection is also published in the development Project, where Acme's
production Team does not exist.

The `team_id` in the file is always the id that the Project Admin wrote. The
server stores it as it is. In a Project that has no Team with this id, the
connection is never offered, because the button needs a Team that exists
there and is active.

If the server refused such a connection, the same folder could not be
deployed to both Projects.

To keep this visible, `deploy` and `deploy --dry-run` print a warning for
each connection whose Team is missing or deactivated. They name it as skipped
and say why, for example: "acme-okta is skipped because its Team does not
exist in this Project". Skipped means that it is not used at sign-in. The file is
still sent and published.

A deactivated Team is handled the same way. Deactivation is final: a
deactivated Team cannot be activated again. A new Team needs a new
connection. The users of the old connection are locked out, as in a provider
change.

## Limits of the first iteration

| Limit | Why | What helps |
| --- | --- | --- |
| Anyone can register an email that is not in use yet, also through a customer's provider. Acme's provider can register `ceo@globex.com` before the person at Globex does. That person then gets `user_already_exists`. | Email is unique per Project, and no field limits a connection to an email domain. | Nothing in the first iteration. |
| A person who already has an account, for example with a password, cannot move to the Team's connection. They do not join the Team through it. | An existing email gets no link and no membership. | An admin adds them to the Team by hand. Later: "Existing-account linking". |
| A person who works with two customers cannot use the second customer's provider. | The same. | The same. |
| A Team that changes its provider locks out its existing users. | See [What a provider change costs today](#what-a-provider-change-costs-today). | Later: "Existing-account linking". |
| Deactivating a Team is final. The users of its connection are locked out. | A deactivated Team cannot be activated again. | A new Team and a new connection, for new people only. |
| `enabled` goes live only with a deployment. | It is a config field. | Open question: a runtime switch. |
| A config rollback switches a retired connection on again, and the new one off. | The rollback brings back the old release. | A new deployment. |
| A Team's page with SSO only has nothing to click while its connection is off. | A step with only the switch is valid. | `deploy` warns about such a step. |
| A Team cannot show less than the page of an app that has its own flow definition. | An app's flow definition wins over a Team's. | None in this epic. |
| A Project can have fewer than 50 team connections. | See below. | Raising the limit of a release. |
| Two releases on two origins can each have a different enabled connection for one Team. | The limit of one enabled connection holds per release, and a Project can serve two releases on two origins (ADR 035, amendment of 2026-10-08). | None in this epic. |
| Users from a team connection do not show up under the Team filter of the session list. | ADR 060 links a session to a Team through the lifecycle owner, and these users are self-owned. | None in this epic. |
| A property marked `x-unique: "team"` is unique inside the Team at sign-up, but unique in the whole Project when it is added later with `PATCH`. | These users have no owning Team. | None in this epic. |
| A public provider as a team connection lets anyone with an account join the Team. | The provider decides who can sign in, see [Who can join a Team](#who-can-join-a-team). | A client that is limited at the provider, for example a Google client limited to one Workspace. |
| A deleted user who signs in again through the connection registers again and joins the Team again. | A deleted user is a new person for the server, see [Who gets a membership](#who-gets-a-membership). | Block the person at the provider. |
| A person whom an admin adds to a second Team still signs in through the first Team's provider. So whoever controls that provider can sign in as a member of the second Team. | See [An email that already has an account](#an-email-that-already-has-an-account). | None in this epic. The admin who adds the person accepts this. |
| A connection file works in one Project only. | A `team_id` belongs to one Project. | One file per Project in the same folder. |
| Credentials are stored on the server before the deployment. | The file holds only a reference. The value is written separately, see [Secrets and Environments](1-resource-model.md#secrets-and-environments). | None in this epic. |
| The platform project accepts no team connection. | See [The platform project accepts no team connection](#the-platform-project-accepts-no-team-connection). | Changing how a claim picks the Team, outside this epic. |
| On a server without a platform project, a role given to a Team goes to everybody who registered through its team connection. | See [With and without a platform project](#with-and-without-a-platform-project). | Configure a platform project. |

**The limit of 50.** A release can hold at most 50 resources: schemas, flow
definitions, branding, policies, applications, connections and the OAuth
settings. Each team connection counts, also a switched-off one. So a Project
can have fewer than 50 team connections today. The limit keeps the server's
lookups per resource bounded. It was set on the safe side, and it can be
raised when the number of Teams needs it. Raising it is a change of the API
spec (`apps/api/api/openapi/endpoints/releases/create-release-request.yaml`)
and of `maxReleasePointers`. It breaks no client that stays inside the old
limit. The new value is open. The connection story
([#3414](https://github.com/zitadel/nextgen/issues/3414)) checks what it
costs to build a release with many connections.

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
| What gets into a release, and the limit of 50. | `Build`, `autoPinReferences` and `maxReleasePointers` in `internal/service/release_build.go` |
| A user created with a Team. | `CreateUserInput.TeamID` in `internal/service/user.go` |
| `x-unique: "team"` at sign-up and with `PATCH`. | `CreateUser.AttributeTeamScope` and `NewPatchUser` in `internal/domain/user.go` |
| A Team that owns a Project. | `NewClaimTeamAssignment` in `internal/domain/authz.go` |
| A Team with a role on a Project. On a server with a platform project, only Teams of the platform project can get one. | `resolvePrincipalHome` in `internal/service/grant.go` |
| A user with a membership gets no personal Team. | `EnsurePersonalTeam` in `internal/service/personal_team.go` |
| A claim uses the Team of the earliest membership. | `GetPersonalTeamForUser`, `internal/service/claim.go` |
| Email is unique per Project in the default schema. | `packages/config/defaults/default-human-user.json` (path from the repo root) |

## What changes in the other notes

- Each IdP note has an amendment banner that points to ADR 101 and to this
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
| The fields `team_id` and `enabled` and the two switches, in the API contract and in the schema drafts in [`schemas/`](schemas/). | [#3674](https://github.com/zitadel/nextgen/issues/3674) |
| The rules for a team connection and the lookup of the Team's connection in the release. Also the cost of a release with many connections. | [#3414](https://github.com/zitadel/nextgen/issues/3414) |
| The Team context on the flow and the Team's provider on the step. | [#3415](https://github.com/zitadel/nextgen/issues/3415) |
| The membership at registration, and the refusal for a Team that owns a Project or has a role on one. | [#3416](https://github.com/zitadel/nextgen/issues/3416) |
| The validation of the config and the scaffold. | [#3417](https://github.com/zitadel/nextgen/issues/3417) |
| Setting up and switching off a team connection in the CLI, and what `deploy` prints for team connections. | [#3418](https://github.com/zitadel/nextgen/issues/3418), [#3419](https://github.com/zitadel/nextgen/issues/3419) |
| Passing the Team from the login component and the SDKs. | [#3420](https://github.com/zitadel/nextgen/issues/3420) |
| The guide for developers. | [#3422](https://github.com/zitadel/nextgen/issues/3422) |
| "Existing-account linking". | A follow-up, outside this epic |

## Open Points

[ADR 101](../../adrs/101-team-connections.md#open-questions) holds the open
questions. In short:

- **Runtime switch-off:** how to switch a connection off at once, without a
  deployment.
- **Deletion:** how a connection is deleted
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).
- **The limit of 50:** its new value, and the cost of a release with many
  connections.
- **OIDC `/authorize`:** how an app names the Team when it starts the sign-in
  there.
- **Refused registration:** the name of the outcome, and how the check stays
  correct when the Team gets a role at the same moment
  ([#3501](https://github.com/zitadel/nextgen/issues/3501) has the same
  race).
- **A removed file:** what `deploy` does when the file of a team connection
  is removed.

## Related

- [`README.md`](README.md) and areas
  [1](1-resource-model.md), [2](2-auth-method-selection.md),
  [3](3-social-login-flow.md) and [4](4-cli-provider-setup.md)
- [ADR 101](../../adrs/101-team-connections.md) (the decisions, the open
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
  [ADR 082](../../adrs/082-oauth-and-oidc-server.md) §1
- [#1430](https://github.com/zitadel/nextgen/issues/1430),
  [#879](https://github.com/zitadel/nextgen/issues/879),
  [#1013](https://github.com/zitadel/nextgen/issues/1013)
