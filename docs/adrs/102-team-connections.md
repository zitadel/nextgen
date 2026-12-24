# ADR 102: Team Connections

> **Status:** Proposed
> **Date:** 2026-12-07
> **Amendment (2026-12-17):** uses the names from the rename of identity
> providers to connections (#4116, #4118, #4120): `/connections`,
> `publishConnection`, the `connection` document, `zitadel connection create`
> and `.zitadel/connections/`. No decision changed.
> **Context:** Enterprise SSO: one OIDC provider per customer Team
> ([#3354](https://github.com/zitadel/nextgen/issues/3354),
> [#3408](https://github.com/zitadel/nextgen/issues/3408)).
> **Long form:** [`../design/idp/5-team-connections.md`](../design/idp/5-team-connections.md).
> **Builds on:** [ADR 081](081-customer-hosted-login-and-oidc-provider.md)
> §11. ADR 081 leaves two things to the IdP design: the connection that
> belongs to a Team, and the field on the step. This ADR decides both. The
> text of ADR 081 stays as it is.
> **Amends:** [ADR 094](094-project-permission-model.md) §5 (`publishConnection` takes a
> secret, §1) and §7 (one more way to a Team membership, §6 and §7). ADR 094
> carries an amendment note.
> **Related:** [ADR 024](024-user-team-lifecycle-ownership.md),
> [ADR 035](035-configuration-environments.md),
> [ADR 058](058-user-identity-designation-and-references.md),
> [ADR 060](060-session-team-lifecycle-join.md),
> [ADR 064](064-cli-resource-commands.md) §1,
> [ADR 070](070-cli-auth-method-toggles.md),
> [ADR 082](082-oauth-and-oidc-server.md) §3 (declared and registered
> applications, the pattern §1 follows),
> [IdP design notes](../design/idp/README.md),
> [#1013](https://github.com/zitadel/nextgen/issues/1013),
> [#1430](https://github.com/zitadel/nextgen/issues/1430)

## Context

The [design page](../design/idp/5-team-connections.md#the-words) explains the
words Team, connection, slug and release.

### The problem

Acme and Globex use the same app. Each company wants its employees to sign in
with their work account. Maya works at Acme. She should see Acme's provider
on the login page, and she should join Acme's Team when she registers.

A Project cannot do this today:

- A connection belongs to the whole Project. A user schema and an SSO step
  list connections by slug, so every visitor is offered the same providers.
- A person who signs in through a provider for the first time becomes a user
  with no Team.
- `hint.team_id` on `POST /projects/{project_id}/flows` only picks the flow definition.
- A connection cannot be switched off for sign-in, and it cannot be deleted
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).
- A connection is used at sign-in only when the live release pins it.

## Decision

A connection can name one Team. Such a connection is written through the API
and is not part of a release. The app says which Team a visitor is with, and
the login page then offers that Team's provider. A person who registers
through it joins the Team.

The four field names in this section are fixed: `team_id`, `enabled`,
`team_connections` and `sso_team_connection`.

### 1. A team connection names one Team and is written through the API

The connection document gets an optional `team_id`. A connection with a
`team_id` is a **team connection**. A connection without one is a **project
connection**, which is what exists today.

```http
POST /projects/proj_01K9…/connections HTTP/1.1

{
  "connection": {
    "slug": "acme-okta",
    "protocol": "oidc",
    "display_name": "Acme Okta",
    "team_id": "team_01KX…",
    "enabled": true,
    "oidc": { "issuer": "https://acme.okta.com" /* … */ }
  },
  "client_secret": "…"
}
```

- A team connection has no file in `.zitadel/connections/`, and it can only be created with `POST /projects/{project_id}/connections`, the call behind `zitadel connection create`.
  So, a connection file with `team_id` will be rejected by `zitadel deploy`. The server refuses it too: `buildRelease` and `createRelease` do not accept a team connection.

- The `team_id` indicates a team under the same project. The server checks at write time that the Team exists and is active.

- Due to users getting a membership in the team, the team ID cannot be altered after it is written. A new revision cannot add it, change it or remove it. This prevents users being moved without notice to a different team.

- A slug stays unique in the Project, across both kinds of connection. The
  caller of `POST /projects/{project_id}/connections` chooses it. In the first iteration that is the developer, not the customer. A slug names the Team and the provider, such as `acme-okta`, so two customers with the same provider do not clash. `deploy` refuses a file with a slug matching a team connection.

- Writing requires `editor` role on the Project. The operation also carries the client secret of the provider, in a field
  beside the `connection` document. The server stores it encrypted with the
  project's `secret` key, beside the connection, and never returns it.

- The secret is never inside the `connection` document, so no revision holds it. In
  a project connection,
  `oidc.client_secret` holds the name of a project variable. A team
  connection does not have this field, and the server refuses a write that
  contains it.

- `POST /projects/{project_id}/connections` (`publishConnection`) now receives a secret. So it gets the marker
  `x-zitadel-takes-secret` in the API contract, which ADR 094 §5 requires
  for such an operation. With this marker, a consent for the operation is
  never remembered: the person sees the consent step each time a client
  asks for it.

- The first write must carry the secret, and so must a write that changes
  `client_id` or an endpoint of the `oidc` block. Otherwise a write could
  point `token_endpoint` at another host and receive the stored secret.

- A later write with a secret replaces the stored one. A write without a
  secret keeps it, so a change of `enabled` does not need the secret again.

- A team connection holds no reference to a project variable. Its
  `client_id` is written out, and the server refuses a `${{ NAME }}`
  reference there.

- A team connection has no `id_jag` block in the first iteration. The server
  refuses one. Cross App Access finds its user by email in the whole
  Project, not in the Team.

- A connection whose Team is deactivated later stays stored and is not used
  at sign-in.

- The platform project accepts no team connection in the first iteration. The
  server refuses the write there.

### 2. `enabled` switches a team connection off

A team connection has a **required** `enabled`. With `"enabled": false`, nobody
can start a registration or a sign-in through it. Other Teams are not
affected.

- Every write of a team connection states `enabled` as `true` or `false`.
  There is no default. The server refuses a write that leaves it out.

- It is valid only together with `team_id`. The server rejects it
  on a project connection. `id_jag.enabled` is another field and does not change.

- A change of `enabled` is a new revision of the connection, written with
  `POST /projects/{project_id}/connections`. It takes effect at once, for every sign-in that starts after
  the write. No deployment is needed.

- In the first iteration, only one connection per Team has `enabled: true`.
  The server refuses a write that would give a Team a second enabled
  connection. A Team may have more connections that are switched off.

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

- A team connection is offered only when both switches are on.

- The lists and the switches add up. The switch does not replace the lists.
  In the example, every visitor sees "Google", and a visitor with a Team
  context (§4) also sees the provider of that Team.

- `providers` and `sso_providers` hold project connections only. The slug of a team connection in one of them is a validation error.

- A schema with `sso.enabled: true` has a non-empty `providers`, or
  `team_connections: true`, or both. With `sso.enabled: false` it carries neither key, also not with the value `false`.

- For the validator, a step with `sso_team_connection: true` is an SSO step, the same as a step with `sso_providers`.

- A step with the switch and nothing else is valid. `deploy` warns about it, because the page has nothing to click when no team connection can be offered.

### 4. The Team context is `hint.team_id`, kept for the whole flow

The app names the Team when it starts the flow. This Team is the **Team
context**. The server stores it on the flow.

```http
POST /projects/proj_01K9…/flows HTTP/1.1
Origin: https://acme.app.example

{ "purpose": "login", "hint": { "team_id": "team_01KX…" } }
```

- For security purposes, the step never says why no team connection is offered. With the same flow definition, the answer is the same in four cases: the Team is unknown, the Team is deactivated, the Team has no connection, or its connection is switched off.

- The server refuses to start a team connection when the connection's Team is not the flow's Team context, the flow has no Team context, or one of the two switches of §3 is off. The answer is the same as for a provider that the step does not offer.

- The hint only chooses what the page shows. It proves nothing about the person.

- The Team's provider is shown next to the usual sign-in methods of the flow definition. There is no flag to inherit or override these methods.

### 5. A team connection is not part of a release

No release pins a team connection. A sign-in reads the Team's enabled connection from the server, at its newest revision.

Example: Acme moves from Okta to Entra ID. Two writes, no deployment:

| Write | Connection | `enabled` | Acme's page after the write |
| --- | --- | --- | --- |
| 1 | `acme-okta` | `false` | No provider of the Team |
| 2 | `acme-entra` | `true` | Entra ID |

- The release still decides whether team connections are offered at all. The two switches of §3 are in the user schema and in the flow definition, and a release pins both.

- Every origin of the Project sees the same team connections.

- A config rollback does not change a team connection.

- An in-flight sign-in started before a switch-off still finishes. The attempt keeps the revision it started with, and `enabled` is not checked again at the callback.

### 6. Only a registration through the team connection creates the membership

A person who registers through a team connection joins the connection's Team.
Nothing else creates a membership.

- The registration writes the user, the identity link and an active
  membership of the connection's Team, in one transaction.

- The Team comes from the connection, never from the Team context.

- The user and the membership are written the same way as `POST /projects/{project_id}/users` with `lifecycle_owner_team_id` writes them. There is no caller here, so no caller's role is checked. §7 takes the place of that check.

- A returning sign-in creates no membership. So a member that a Project Admin removed stays removed.

- A registration with a password, or through a project connection, creates no membership. This is also true when the flow has a Team context.

- The user is team-owned (ADR 024): the connection's Team owns the user's lifecycle. Deactivating the Team deactivates the user.

- Only a registration through the connection sets the owner. A person added by an admin to the Team keeps their owner. Removing a member does not change the owner, and ADR 024 leaves open what such a removal does.

- Email stays unique per Project. When an account with the same email already exists, the person gets no identity link and no membership. The sign-in ends in the existing `user_already_exists` outcome.

### 7. No registration when membership of the Team allows managing a Project

A Team's role on a Project goes to its members (ADR 094 §7). So a team connection must not add members to a Team that can manage a Project.

*Example: Acme is a customer Team. It owns no Project, so Acme's people can register. On a server without a platform project, the developer's own Team owns the app's Project. Nobody can register through a connection of that Team. On a server with a platform project, a Team of an app's Project cannot own a Project or have a role on one, so the rule never applies there.*

- A new person cannot register through a team connection when its Team owns a Project, or has a viewer, editor or admin role on one. No user is created.

- The rule is checked when the user is created, in the same transaction as the membership. The Team must be active at that moment. This is after the person comes back from the provider: only then the server knows that the person is new.

- The rule only stops new registrations. The connection can still be
  written, and a returning sign-in still works.

## Consequences

### Positive

- A new customer needs one API call. The schema and the flow do not change, and no deployment is needed.
- Nothing of a team connection is in the config folder. So a later iteration can let a customer's admin set it up without the developer.
- No new login UI. The Team's provider is one more button on a step that the login already shows.

### Negative / Risks

These are the known limitations of the first iteration. The
[long form](../design/idp/5-team-connections.md#limits-of-the-first-iteration)
explains each one.

- Anyone can register an email that is not in use yet, also through a
  customer's provider. Acme's provider can register `ceo@globex.com` before
  the person at Globex does. Through `user_already_exists`, a
  customer's provider also learns which emails already have an account (§6).
- A person who already has an account cannot move to the Team's connection
  and does not join the Team through it. So a person who works with two
  customers cannot use the second customer's provider (§6).
- A Team that changes its provider locks out its existing users.
- A team connection is not in the config folder. It has no pull request and
  no `deploy --dry-run` preview, and a staging Project does not get it from
  a release. It is created in each Project by its own API call.
- The server finds a connection at sign-in in two ways: through the release
  for a project connection, and by Team for a team connection.
- A provider's secret is stored in two ways: as a project variable for a
  project connection, and beside the connection for a team connection. A
  team connection has one secret for every origin of the Project (§1).
- A write that replaces the secret or the `client_id` can fail a sign-in
  that is in flight, because the secret is not stored per revision (§1).
- A stored secret stays on the server until the connection can be deleted
  (#1013), also after a switch-off and after the Team is deactivated.
- A Team cannot show less than the page of an app that has its own flow
  definition, because an app's flow definition wins over a Team's.
- Deactivating a Team is final, and it deactivates every user who registered
  through its connection (§6). A new Team needs a new connection.
- Until the server checks the status of a user (#553), a deactivated user
  keeps open sessions and can still sign in with a password or a passkey.
- A write is the whole document, and the server does not compare it with the
  newest revision. So a write that was prepared before a switch-off can
  switch the connection on again (§2).
- A team connection is the first thing that creates team-owned users in
  large numbers. The conditions that ADR 094 §7 lists for the deactivation
  of a Team that owns users are still open, among them the cost of the
  cascade (#4037).
- A public provider as a team connection lets anyone with an account join the
  Team, unless its client is limited at the provider (§6).
- A deleted user who signs in again through the connection registers again
  and joins the Team again. To keep a person out, block them at the provider
  (§6).
- A person whom an admin adds to a second Team still signs in through the
  first Team's provider. So whoever controls that provider can sign in as a
  member of the second Team. Deactivating the first Team deactivates the
  person and ends the membership of the second Team too (§6).
- On a server without a platform project, a role given to a Team later goes
  to everybody who registered through its team connection (§7).

## Open questions

- The name of the secret field in the body of `POST /projects/{project_id}/connections` (§1). The API
  contract story decides it.
- How to switch a project connection off at once, without a deployment
  ("imperative runtime disable",
  [IdP notes](../design/idp/1-resource-model.md#open-points)). A team
  connection has `enabled` for this (§2).
- Who chooses the slug when a customer's admin creates the connection. Two
  customers may ask for the same slug, and the refusal would tell one of
  them that the other exists. This must be settled before that iteration.
- How a connection is deleted. This stays with #1013.
- How an app names the Team when it starts the sign-in at the OIDC
  `/authorize` endpoint. §4 covers an app that starts the flow itself.
- The name of the outcome a person gets when §7 refuses the registration.
- How the limit of one enabled connection per Team (§2) holds when two
  writes arrive at the same moment, and what a sign-in does when a Team has
  two.
- How the check of §7 stays correct when the Team gets a role at the same
  moment
  ([#3501](https://github.com/zitadel/nextgen/issues/3501) has the same race).

## Rejected alternatives

| Alternative | Why not |
| --- | --- |
| A team connection as a file in a release | A customer's admin can never make a deployment, so a file blocks the later iteration. Each file would also count for the limit of 50 resources per release, and a config rollback would switch a retired connection on again. |
| A customer's admin writes the connection in the first iteration | Postponed. It needs a role on the Team, which [ADR 099](099-roles-at-every-level.md) proposes, and screens. |
| A project variable for the secret of a team connection | A deployment freezes the variables, so a secret set later is not visible at sign-in. And a customer's admin could not be allowed to write the variables of the whole Project. |
| A secret that the server generates and keeps as a hash, as for a registered application | The provider issues this secret, and the server must send it to the provider. So the server must be able to read it. |
| A list of connections on the Team resource | The connection already has revisions and a write call. One `team_id` on it is enough. |
| A general `audience` field on the connection | The IdP notes already dropped it. One Team is all that is needed. |
| A Team that can change later | Identity links and memberships were created for the first Team. |
| Deleting the connection instead of `enabled` | Not possible yet (#1013). |
| `enabled` on a project connection | A project connection is switched off by removing its slug. |
| Several enabled connections per Team | Postponed, not rejected (§2). |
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
| A self-owned user | ADR 024 expects a team-owned user for the provisioning of one customer. A self-owned user would stay active after the Team is deactivated, and would not show under the Team filter of the session list (ADR 060). |
| Refusing the write when the Team can manage a Project | Roles change later, and returning sign-ins must keep working. |
| Refusing a role for a Team that has a team connection | Not in the first iteration. It only matters on a server without a platform project (§7). |
| Creating the user without the membership | The same sign-up would quietly give a different result. |
| Changing how a claim picks the Team | It would remove one reason for refusing team connections on the platform project. Another one stays: ADR 024 lets only an operator create a team-owned user there. Outside this epic. |
| Linking automatically when the verified email matches | A provider that a customer runs could take over an account. |
| Email unique per Team | One person would get two accounts (ADR 058). |
| Linking after the person proves the existing account | Postponed as "Existing-account linking". |
| A membership without a link for an existing email | It would give access to the Team because of an email that a provider run by a customer sent. |

## Amendment (2026-12-24): no stored flows

Stored login flows are retired
([ADR 104 §10](104-sign-in-calls-from-a-browser.md#10-stored-flows-end)). Two
decisions above lose their place, and the epic has to give them a new one:

- **§3:** only the switch in the user schema is left. A login offers what the
  schema allows, so `sso_team_connection` on a step has nothing to be on.
- **§4:** `hint.team_id` went with `POST /flows`. The Team context stays as
  decided: the app names the Team when it starts the sign-in, and the server
  keeps it on the attempt. The field on `createSignIn` and `createSignUp` that
  carries it does not exist yet. It comes with the first story that reads it.

A Team can no longer get a flow definition of its own. To show a Team its
provider only, the app draws that page, or our login gets an option for it.
