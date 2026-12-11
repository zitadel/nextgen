# ADR 098: Team Connections

> **Status:** Proposed
> **Date:** 2026-12-07
> **Context:** Enterprise SSO: one OIDC provider per customer Team
> ([#3354](https://github.com/zitadel/nextgen/issues/3354),
> [#3408](https://github.com/zitadel/nextgen/issues/3408)).
> **Long form:** [`../design/idp/5-team-connections.md`](../design/idp/5-team-connections.md).
> It has the full user journey, the reasons, the limits and the pointers into
> the code. This ADR holds the decisions, each with one short example.
> **Builds on:** [ADR 081](081-customer-hosted-login-and-oidc-provider.md)
> §11. ADR 081 leaves two things to the IdP design: the connection that
> belongs to a Team, and the field on the step. This ADR decides both. The
> text of ADR 081 stays as it is.
> **Amends if accepted:** [ADR 024](024-user-team-lifecycle-ownership.md)
> (who owns a user that signs up through the SSO of one customer tenant, §6)
> and [ADR 094](094-project-permission-model.md) §7 (one more way to a Team
> membership, §6 and §7).
> **Related:** [ADR 035](035-configuration-environments.md),
> [ADR 058](058-user-identity-designation-and-references.md),
> [ADR 060](060-session-team-lifecycle-join.md),
> [ADR 070](070-cli-auth-method-toggles.md),
> [IdP design notes](../design/idp/README.md),
> [#1013](https://github.com/zitadel/nextgen/issues/1013),
> [#1430](https://github.com/zitadel/nextgen/issues/1430)

## Context

### Terms

- A **Team** is a group of users inside a Project. In a developer's app, a
  Team stands for one company that uses the app, such as Acme.
- A **connection** is a config file under `.zitadel/idps/`. It tells Zitadel
  how to sign people in through one identity provider, such as Okta or
  Entra ID. User schemas and flow steps point to it by its **slug**.
- A **release** is a fixed set of config versions. A deployment makes one
  release live.

### The problem

Acme and Globex use the same app. Each company wants its employees to sign in
with their work account. Maya works at Acme. She should see Acme's provider
on the login page, and she should join Acme's Team when she registers.

A Project cannot do this today:

- A connection belongs to the whole Project. A user schema and an SSO step
  list connections by slug, so every visitor is offered the same providers.
- A person who signs in through a provider for the first time becomes a user
  with no Team.
- `hint.team_id` on `POST /flows` only picks the flow definition.
- A connection cannot be switched off, and it cannot be deleted
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).

## Decision

A connection file can name one Team. The app says which Team a visitor is
with, and the login page then offers that Team's provider. A person who
registers through it joins the Team.

The four field names in this section are fixed: `team_id`, `enabled`,
`team_connections` and `sso_team_connection`.

### 1. A team connection is a connection file that names one Team

The connection file gets an optional `team_id`. A connection with a `team_id`
is a **team connection**. A connection without one is a **project
connection**, which is what exists today.

```jsonc
// .zitadel/idps/acme-okta.json
{
  "slug": "acme-okta",
  "protocol": "oidc",
  "display_name": "Acme Okta",
  "team_id": "team_01KX…",
  "oidc": { "issuer": "https://acme.okta.com" /* … */ }
}
```

- `team_id` holds the id of a Team of the same Project, written out in the
  file.
- It never changes after the first publish. A new revision cannot add it,
  change it or remove it.
- A slug stays unique in the Project, across both kinds of connection.
- Publishing does not check that the Team exists. The same config folder is
  deployed to several Projects, for example development and production, and
  each Team exists in only one of them.
- A connection whose Team is missing in the Project, or deactivated, stays
  deployed and is not used at sign-in. `deploy` and `deploy --dry-run` warn
  for each such connection: they name it as skipped and say why.

### 2. `enabled` switches a team connection off

A team connection gets an optional `enabled`. With `"enabled": false`, nobody
can start a registration or a sign-in through it. Other Teams are not
affected.

- `enabled` defaults to `true`.
- It is valid only together with `team_id`. `deploy` and the server rejects it
  on a project connection.
- It takes effect with a deployment. It is the planned way to retire or
  replace the provider of one Team. It is not an emergency switch.
- Only one Team's connection has `enabled: true` in one release. Building a release with two connections with `enabled: true` is refused. A Team may have more connections that are
  switched off.
- This is a limit for the first iteration. Several enabled
  connections per Team is postponed, not rejected.

### 3. One switch in the user schema and one on the SSO step

Team connections are not listed by slug. The user schema gets one switch,
and the SSO step gets one switch. The schema says what is allowed, and the
flow says what is shown (ADR 070).

```jsonc
// user schema
"x-auth-methods": {
  "sso": { "enabled": true, "providers": ["google"], "team_connections": true }
}

// a step of the login flow
"sso_providers": ["google"],
"sso_team_connection": true
```

- A team connection is offered only when both `x-auth-methods.sso.team_connections` and `sso_team_connection` are on.
- The slug of a team connection in `providers` or `sso_providers` is a
  validation error. `deploy` stops and names the slug.
- With `sso.enabled: true`, the `sso` entry of the schema has a non-empty
  `providers`, or `team_connections: true`, or both. With
  `sso.enabled: false` it has neither.
- For the checks on a step, the switch counts as if the step listed a
  provider. For example, the step must say where the flow goes after an SSO
  sign-in.
- A step whose only input is the switch is valid. When no team connection can
  be offered, the engine returns the step without the provider button.
  `deploy` warns about such a step.

### 4. The Team context is `hint.team_id`, kept for the whole flow

The app names the Team when it starts the flow. This Team is the **Team
context**. The server stores it on the flow.

```http
POST /flows HTTP/1.1
Origin: https://acme.app.example

{ "project_id": "proj_01K9…", "purpose": "login", "hint": { "team_id": "team_01KX…" } }
```

- For security purposes, the step never says why no team connection is offered. With the same flow
  definition, the answer is the same in four cases: the Team is unknown, the
  Team is deactivated, the Team has no connection, or its connection is
  switched off.
- The choice of the flow definition does not look at the Team's status, as
  today. A definition that names a Team id is also chosen when that Team is
  deactivated.
- The server refuses to start a team connection when the connection's Team is
  not the flow's Team context, or the flow has no Team context.
- The hint only chooses what the page shows. It proves nothing about the
  person and gives nobody access.
- The Team's provider is shown next to the usual sign-in methods of the flow
  definition. There is no flag to inherit or override these methods. To show
  less, the Team gets its own flow definition (`audience.team_ids`). An app's
  flow definition wins over a Team's, as today.

### 5. A team connection follows the release

A sign-in looks for the Team's enabled connection among the connections of
the release that serves the request.

Example. Acme moves from Okta to Entra ID. One deployment sends both files:

| File | `team_id` | `enabled` |
| --- | --- | --- |
| `acme-okta.json` | Acme's Team | `false` |
| `acme-entra.json` | Acme's Team | `true` |

- The limit of §2 is checked inside one release, not at each single publish.
  So a provider change ships as one deployment, as in the example.
- A team connection gets into a release only when the deployment sends its
  file. So each deployment sends every team connection file.
- When a file is removed, the next release does not have it, and its
  connection is no longer offered. The connection and its identity links stay
  on the server (#1013).
- An in-flight sign-in started before a switch-off still finishes. `enabled` is not
  checked again at the callback.

### 6. Only a registration through the team connection creates the membership

A person who registers through a team connection joins the connection's Team.
Nothing else creates a membership.

- The registration writes the user, the identity link and an active
  membership of the connection's Team, in one transaction.
- The Team comes from the connection, never from the Team context.
- The user and the membership are written the same way as `POST /users` with
  `team_id` writes them. There is no caller here, so no caller's role is
  checked. §7 takes the place of that check.
- A returning sign-in creates no membership. So a member that a Project Admin
  removed stays removed.
- A registration with a password, or through a project connection, creates no
  membership. This is also true when the flow has a Team context.
- The user is self-owned. This ADR does not add a third kind of lifecycle
  owner (ADR 024). Directory and SCIM provisioning are not changed.
- This is the amendment of ADR 024. Its lifecycle table lists "JIT
  provisioning" as a typical source of a team-owned user, and ADR 060 reads
  that as covering the SSO of one customer tenant. A sign-up through a team
  connection is such a case, and it still gives a self-owned user.
- No field limits a team connection to an email domain or to a claim value.
  The provider decides who can sign in, and so who joins the Team.

### 7. No registration when membership of the Team allows managing a Project

A Team's role on a Project goes to its members (ADR 094 §7). So a team
connection must not add members to a Team that can manage a Project.

Example. Acme is a customer Team. It owns no Project, so Acme's people can
register. The developer's own Team owns the app's Project. Nobody can
register through a connection of that Team.

- A new person cannot register through a team connection when its Team owns a
  Project, or has a viewer, editor or admin role on one. No user is created.
- A grant that only gives a Team access to an app does not exist in the API
  today. So it is not part of the rule.
- The rule is checked when the user is created, in the same transaction as
  the membership. The Team must be active at that moment.
- The rule only stops new registrations. The connection can still be
  deployed, and a returning sign-in still works.
- A role that the Team gets later goes to every member, also to people who
  registered through the connection. This is accepted in the first iteration.
  It can only happen on a server without a platform project.
- The platform project accepts no team connection in the first iteration. The
  server refuses to publish one there.

### 8. Email stays unique per Project

Team connections do not change how email is unique. An email that already has
an account gets nothing from a team connection.

Example. Bob registered through Acme's provider. Later he signs in at
Globex's provider with the same email. He gets no second account, no link to
Globex's provider and no membership of Globex's Team.

- The default schema keeps email `x-unique: "project"`. Nothing changes
  here. This is a first iteration limitation.
- When an account with a matching email already exists, a team connection gives the person
  no identity link and no Team membership. The sign-in ends in the existing
  `user_already_exists` outcome.
- A Project Admin can add that person to the Team by hand
  ([#1430](https://github.com/zitadel/nextgen/issues/1430)).
- "Existing-account linking" is a follow-up. There, the person first proves
  that the existing account is theirs.
- The Team context does not make it possible to sign in with an identifier
  that is unique only inside a Team. ADR 058 keeps that under "Revisit
  later".

## Consequences

### Positive

- A new customer needs one connection file and a deployment. The schema and
  the flow do not change.
- No new login UI. The Team's provider is one more button on a step that the
  login already shows.
- Team membership follows the provider. Who signs up through Acme's provider
  joins Acme's Team.
- Existing project connections work as before.

### Negative / Risks

These are the known limitations of the first iteration. The
[long form](../design/idp/5-team-connections.md#limits-of-the-first-iteration)
explains each one.

- Anyone can register an email that is not in use yet, also through a
  customer's provider. Acme's provider can register `ceo@globex.com` before
  the person at Globex does (§8).
- A person who already has an account cannot move to the Team's connection
  and does not join the Team through it (§8).
- A person who works with two customers cannot use the second customer's
  provider (§8).
- A Team that changes its provider locks out its existing users.
- Deactivating a Team is final. A new Team needs a new connection, and the
  users of the old one are locked out.
- `enabled` takes effect only with a deployment. A config rollback switches a
  retired connection on again, and the new one off.
- A Team's page with SSO only has nothing to click while its connection is
  off (§3).
- A Team cannot show less than the page of an app that has its own flow
  definition, because an app's flow definition wins over a Team's (§4).
- A Project can have fewer than 50 team connections. A release holds at most
  50 resources, and each team connection counts, also a switched-off one
  (§5).
- Two releases on two origins can each have a different enabled connection
  for one Team, because the limit holds per release (§2, ADR 035).
- Users from a team connection do not show up under the Team filter of the
  session list, because they are self-owned (ADR 060).
- A property marked `x-unique: "team"` is unique inside the Team at sign-up,
  and unique in the whole Project when it is added later, because these users
  have no owning Team (§6).
- A public provider as a team connection lets anyone with an account join the
  Team, unless its client is limited at the provider (§6).
- A deleted user who signs in again through the connection registers again
  and joins the Team again. To keep a person out, block them at the provider
  (§6).
- A person whom an admin adds to a second Team still signs in through the
  first Team's provider. So whoever controls that provider can sign in as a
  member of the second Team (§8).
- A connection file works in one Project only.
- Credentials are stored on the server before the deployment.
- The platform project accepts no team connection (§7).
- On a server without a platform project, a role given to a Team goes to
  everybody who registered through its team connection (§7).

When this ADR is accepted, ADR 024 and ADR 094 §7 get an amendment note that
points here.

## Open questions

- How to switch a connection off at once, without a deployment ("imperative
  runtime disable"), for both kinds of connection
  ([IdP notes](../design/idp/1-resource-model.md#open-points)).
- How a connection is deleted. This stays with #1013.
- The new value of the limit of 50 resources per release, and the cost of
  building a release with many connections
  ([#3414](https://github.com/zitadel/nextgen/issues/3414) checks the cost).
- How an app names the Team when it starts the sign-in at the OIDC
  `/authorize` endpoint. §4 covers an app that starts the flow itself.
- The name of the outcome a person gets when §7 refuses the registration.
- How the check of §7 stays correct when, at the same moment, the Team gets a
  role or is deactivated
  ([#3501](https://github.com/zitadel/nextgen/issues/3501) has the same race).
- What `deploy` does when the file of a team connection is removed: accept
  it as a second way to switch off, warn, or ask for `enabled: false` first.
  The config story decides this.

## Rejected alternatives

| Alternative | Why not |
| --- | --- |
| A connection the customer manages through the API at runtime | Postponed. It needs its own permissions and screens. [ADR 064](064-cli-resource-commands.md) §1 and [ADR 082](082-oauth-and-oidc-server.md) §1 mention this case. |
| A list of connections on the Team resource | Teams are runtime data. Connections are configuration. |
| A general `audience` field on the connection | The IdP notes already dropped it. One Team is all that is needed. |
| A Team that can change later | Identity links and memberships were created for the first Team. |
| Deleting the connection instead of `enabled` | Not possible yet (#1013). |
| A runtime command to switch a team connection off | It stays an open question, for emergencies. |
| `enabled` on a project connection | A project connection is switched off by removing its slug. |
| Several enabled connections per Team | Postponed (§2). |
| One slug per Team in the lists | A step takes at most 20 slugs. And every new customer would need a config change. |
| A "source" list, as ADR 081 worded it | There is only one source. A boolean is enough. |
| An inherit or override flag | To show less, a Team gets its own flow definition. |
| A second field next to the hint | The two could disagree. |
| Finding the Team from the email domain | Teams have no verified domains. |
| A step where the person picks the Team | It would show the list of customers. |
| A different answer for unknown, deactivated, no connection and switched off | A caller could tell a Team that does not exist from a Team without a connection. |
| A membership on every sign-in | A removed member would come back. |
| A membership from the Team context | The hint proves nothing. |
| A `pending` membership that an admin approves | The provider is the proof. |
| A team-owned user | The server has no way to make a Team the owner of a user (ADR 024). |
| Refusing the deployment when the Team can manage a Project | Roles change later, and returning sign-ins must keep working. |
| Refusing a role for a Team that has a team connection | Not in the first iteration. It only matters on a server without a platform project (§7). |
| Creating the user without the membership | The same sign-up would quietly give a different result. |
| Changing how a claim picks the Team | It would make the refusal of team connections on the platform project unneeded. But it is outside this epic. |
| Linking automatically when the verified email matches | A provider that a customer runs could take over an account. |
| Email unique per Team | One person would get two accounts (ADR 058). |
| Linking after the person proves the existing account | Postponed as "Existing-account linking". |
| A membership without a link for an existing email | It would give access to the Team because of an email that a provider run by a customer sent. |
