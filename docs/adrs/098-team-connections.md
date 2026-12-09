# ADR 098: Team Connections

> **Status:** Proposed
> **Date:** 2026-12-07
> **Context:** Enterprise SSO: one OIDC provider per customer Team
> ([#3354](https://github.com/zitadel/nextgen/issues/3354),
> [#3408](https://github.com/zitadel/nextgen/issues/3408)).
> **Builds on:** [ADR 081](081-customer-hosted-login-and-oidc-provider.md)
> §11. ADR 081 describes how it works, but leaves two things to the IdP
> design: the connection that belongs to a Team, and the field on the step.
> This ADR decides both. The text of ADR 081 stays as it is.
> **Amends if accepted:** [ADR 024](024-user-team-lifecycle-ownership.md)
> (who owns a user that signs up through the SSO of one customer tenant, §8)
> and [ADR 094](094-project-permission-model.md) §7 (one more way to a Team
> membership, §8 and §10).
> **Related:** [ADR 054](054-customer-collaboration-grants.md) §1 and §2,
> [ADR 058](058-user-identity-designation-and-references.md) §1,
> [ADR 060](060-session-team-lifecycle-join.md),
> [ADR 063](063-resource-revisions-fixed-id-and-revision-id.md),
> [ADR 064](064-cli-resource-commands.md) §1,
> [ADR 070](070-cli-auth-method-toggles.md),
> [ADR 082](082-oauth-and-oidc-server.md) §1,
> [ADR 035](035-configuration-environments.md),
> [ADR 008](008-users-eav-store.md),
> [IdP design notes](../design/idp/README.md),
> [#1430](https://github.com/zitadel/nextgen/issues/1430),
> [#879](https://github.com/zitadel/nextgen/issues/879),
> [#1013](https://github.com/zitadel/nextgen/issues/1013)

## Context

Each customer Team brings its own company provider. Acme signs its people in
with Okta or Entra ID. Globex uses another one. Maya works at Acme. She should
sign in to the customer's app through Acme's provider. Bob works with both
Acme and Globex.

What exists today:

- A connection belongs to the whole Project. A connection has a slug: a short
  name that schemas and steps use to point to it. A user schema lists slugs
  in `x-auth-methods.sso.providers`. An SSO step lists slugs in
  `sso_providers`, at most 20 per step.
- When a person signs in through a provider for the first time, the server
  creates a user with no Team
  (`CreateLinked` in `internal/service/flow_sso_identity_resolver.go`).
- `hint.team_id` on `POST /flows` only picks the flow definition. The server
  does not store it on the flow
  (`audienceScore` in `internal/flowengine/entry_definition.go`).
- A connection has no field to switch it off. It cannot be deleted either
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).

So a Project cannot show Acme's provider to Acme's people only. And a person
who signs in through it does not join Acme's Team.

### Answered by product

Product answered two questions on 2026-11-30 on #3354
([comment](https://github.com/zitadel/nextgen/issues/3354#issuecomment-7274798714)):

- The rule for an email that already has an account (§11) stays in the first
  iteration. Bob registered through Acme's provider. He cannot sign in
  through Globex's provider just because his email matches. An admin can add
  him to the Globex Team. "Existing-account linking" is a follow-up, with its
  own priority.
- Each Project gets its own Team and its own connection. So a development
  Project and a production Project each have their own. `deploy` and
  `deploy --dry-run` list each skipped connection and say why. Skipped means
  that it is not used at sign-in (§1).

## Decision

### 1. A team connection is a connection file that names one Team

- The connection file gets an optional `team_id`. It holds the id of a Team
  of the same Project, written out in the file.
- A connection with a `team_id` is a team connection. A connection without
  one is a project connection.
- The value never changes after the first publish. A new revision cannot add
  it, change it or remove it. So a project connection never becomes a team
  connection, and a team connection never becomes a project connection.
- Like `protocol`, `subject_claim` and `oidc.issuer`, `team_id` stays the
  same for the whole life of the connection
  (`IDPConnectionImmutableFieldsChanged` in
  `internal/domain/idp_connection.go`).
- A slug is still unique in the Project, across team connections and project
  connections.
- The field is called `team_id`. ADR 024 allows this name only where the
  resource relates to a Team through membership. A connection has only one
  relation to a Team, and that relation creates memberships (§8). So the name
  cannot be misread.
- Publishing does not require the Team to exist. The server does not check
  it.
- A connection whose Team does not exist in the Project stays deployed. So
  does a connection whose Team is deactivated. Neither is used at sign-in, so
  it offers nothing.
- `deploy` and `deploy --dry-run` print a warning for each such connection.
  They name it as skipped and say why, for example: "acme is skipped because
  its Team does not exist in this Project".
- Skipped means not used at sign-in. The file is still sent and published.
- This lets one config folder serve a development Project and a production
  Project. The folder holds the connections of all Projects side by side,
  each with its own slug. Acme's production connection is also published in
  the development Project. It offers nothing there, because Acme's
  production Team does not exist there. `deploy` says so.
- Deactivation is final. A deactivated Team cannot be activated again
  (`DeactivateTeam` in `internal/storage/dialect/postgres/team.go`; no service
  function reactivates a Team).

### 2. `enabled` switches a team connection off

- `enabled` is an optional boolean. The default is `true`.
- It is allowed only together with `team_id`. `deploy` and the server reject
  it on a project connection.
- A project connection is switched off as today: remove its slug from the
  schema and from the flow.
- The IdP notes called an `enabled` field "Not planned"
  ([area 1](../design/idp/1-resource-model.md#deferred-and-cut-fields)). An
  open point there also says a disable must never be a configuration field.
  This ADR answers both. `enabled` is the planned way to retire or replace the
  provider of one Team. It is not the emergency switch.
- A way to switch a connection off at once, without a deployment, is still an
  open point, for both kinds of connection. The notes call it "imperative
  runtime disable".
- The cost we accept: the field goes live only with a deployment. And a
  config rollback switches a retired connection on again.
- A connection cannot be deleted today. #1013 decides how deletion works.

### 3. At most one enabled connection per Team, in the first iteration

A Team may have several connections, for example an old one that is switched
off. At most one of them has `enabled: true` in one release. The build of a
release refuses two enabled connections for one Team. Product agreed to this
rule for the first iteration. Several enabled connections per Team is
postponed, not rejected.

### 4. One switch in the user schema and one on the SSO step

- The user schema gets `x-auth-methods.sso.team_connections` (boolean). The
  SSO step gets `sso_team_connection` (boolean).
- This ADR decides four names: `team_id`, `enabled`, `team_connections` and
  `sso_team_connection`.
- A team connection is offered only when both switches are on. The user's
  schema allows it, and the step shows it.
- A team connection is offered through the two switches. It is not offered
  through a slug in `providers` or `sso_providers`.
- Listing the slug of a team connection in one of these lists is a
  validation error. `deploy` stops and names the slug. The entry would have
  no effect, so it is always a mistake.
- The `sso` entry under `x-auth-methods` in the user schema is called the
  slot here. With `sso.enabled: true`, the slot has a non-empty `providers`,
  or `team_connections: true`, or both. This replaces the rule "providers is
  required and non-empty" of
  [area 2](../design/idp/2-auth-method-selection.md#providers-and-enabled-must-agree).
- That note argues that a missing list must not mean "every connection is
  allowed". This still holds, because each schema turns the switch on
  itself.
- A slot with `enabled: false` has neither `providers` nor
  `team_connections`.
- The split follows ADR 070: the schema says what is allowed, and the flow
  says what is shown.
- For the checks on a step, the switch counts as if the step listed a
  provider. For example, the step must say where the flow goes after an SSO
  sign-in.
- ADR 081 §11 spoke of a "source" field on the step. There is only one
  source, so a boolean is enough.

### 5. A step with only the switch is valid

- When no team connection can be offered, the engine shows the step without
  the provider button.
- No new engine behaviour is needed. The engine already returns a step with
  no fields, no actions and no providers. It already removes a provider
  button after a sign-in through that provider ran into an existing account
  (`buildStep` in `internal/flowengine/render.go`).
- `deploy` warns about a step whose only input is the switch.
- So a Team can have a page with SSO only, through its own flow definition
  (`audience.team_ids`). While that Team's connection is off, the page has
  nothing to click.

### 6. The Team context is `hint.team_id`, kept for the whole flow

- The Team context is the Team that the app names when it starts the sign-in.
  The server stores it on the flow.
- The step never says why no team connection is offered. With the same flow
  definition, the answer is the same in four cases: the Team is unknown, the
  Team is deactivated, the Team has no connection, or its connection is
  switched off. A caller cannot tell these four cases apart from the step.
- The choice of the flow definition does not look at the Team's status. A
  definition that names a Team id in `audience.team_ids` is chosen for that
  id, also when the Team is deactivated (`audienceScore`).
- The Team's page shows the Team's provider next to the usual sign-in methods
  of the flow definition.
- There is no flag to inherit or override these methods. To show less, the
  Team gets its own flow definition (`audience.team_ids`).
- An app's flow definition wins over a Team's (`audienceScore` scores an app
  match above a Team match). A sign-in for an authorization request carries
  the application of its client, when the client belongs to one
  (`internal/api/flow.go`). So a Team cannot show less than the page of such
  an app.
- The server refuses to start a team connection when the connection's Team is
  not the flow's Team context, or the flow has no Team context.
- This check only keeps the Team context and the connection in line. It does
  not give anyone access, because the caller chooses the hint. What a person
  can reach is decided by the provider (§9) and by §10.
- The hint comes from the app's page. It only chooses what the page shows. It
  proves nothing about the person. The
  [flow engine guide](../design/flowengine/flow-engine-guide.md) already says
  that audience hints are routing suggestions, not a security boundary.

### 7. A team connection follows the release

- A release is a fixed set of config versions that a deployment makes live.
  It holds one revision of each connection it contains (`Pointers` of
  `Release` in `internal/domain/release.go`).
- A sign-in looks for the Team's enabled connection among the connections of
  the release that serves the request.
- The one-per-Team rule of §3 is checked inside one release, not at each
  single publish. So a provider change ships as one deployment: the old
  connection off, the new one on.
- A team connection gets into a release only when the deployment sends its
  file (`Build` in `internal/service/release_build.go`).
- A project connection is also added when a schema or a step names its slug.
  A team connection is never named that way, so this never adds it
  (`autoPinReferences`). Each deployment therefore sends every team connection
  file.
- When a file is removed, the next release does not have it, so its
  connection is no longer offered. The connection and its identity links stay
  on the server (#1013).
- A release can hold at most 50 resources: schemas, flow definitions,
  branding, policies, applications, connections and the OAuth settings
  (`maxReleasePointers` in `internal/service/release_build.go`). Each team
  connection counts, also a switched-off one. So a Project can have fewer
  than 50 team connections today (see Open points).
- The limit keeps the server's lookups per resource bounded. It was set on
  the safe side, and it can be raised when needed. Raising it is a change of
  the API spec and of `maxReleasePointers`, and it breaks no client that
  stays inside the old limit
  (`apps/api/api/openapi/endpoints/releases/create-release-request.yaml`).
- The rule of §3 holds per release. A Project can serve two releases at the
  same time on two origins (ADR 035, amendment of 2026-10-08). Each release
  can then have a different enabled connection for the same Team.
- A sign-in that started before a switch-off still finishes. The attempt
  keeps the revision it started with
  ([area 1, Referencing by Slug](../design/idp/1-resource-model.md#referencing-by-slug)).
  `enabled` is not checked again at the callback.
- The rule of §10 and the status of the Team are checked when the user is
  created (§8).

### 8. Only a registration through the team connection creates the membership

- The Team comes from the connection, never from the Team context.
- The membership is a normal, active membership. It is written in the same
  transaction as the user and the identity link.
- The user and the membership are written the same way as `POST /users` with
  `team_id` writes them (`CreateUserInput.TeamID` in
  `internal/service/user.go`).
- There is no caller here, so no caller's role is checked. §10 takes the
  place of that check.
- This has one known effect on a property marked `x-unique: "team"`. At
  sign-up its value is unique inside that Team
  (`CreateUser.AttributeTeamScope` in `internal/domain/user.go`). A value
  added later with `PATCH` is unique in the whole Project, because these
  users have no owning Team (`NewPatchUser` in `internal/domain/user.go`).
- A returning sign-in creates no membership. So a member that a Project Admin
  removed stays removed.
- This holds as long as the user exists. If the user is deleted, the next
  sign-in through the connection is a new registration. To block a person,
  block them at the provider.
- A registration with a password, or through a project connection, creates no
  membership. This is also true when the flow has a Team context.
- The user is self-owned. The server has no way today to make a Team the
  owner of a user (ADR 024). This ADR does not add a third kind of lifecycle
  owner.
- ADR 024 says that "enterprise directory/SCIM provisioning for one customer
  tenant normally creates team-owned users". Its lifecycle table lists "JIT
  provisioning" as a typical source of a team-owned user.
  [ADR 060](060-session-team-lifecycle-join.md) reads this as covering that
  tenant's SSO too.
- A sign-up through a team connection is such a case, and it still gives a
  self-owned user. Directory and SCIM provisioning are not changed by this
  ADR.
- This is one more way to a membership, next to the two that ADR 094 §7
  lists. §10 is what keeps ADR 094 §7 true for this way.

### 9. The provider decides who joins the Team

- A company provider, such as Acme's Okta or Entra ID, lets in Acme's people
  only.
- A public provider lets in anyone with an account. As a team connection, it
  lets anyone join the Team. The exception is a client at the provider that
  is limited, for example a Google client limited to one Workspace.
- Zitadel has no field that limits a connection to an email domain or to a
  claim value. This is how the model works, not a defect. Who can sign in is
  limited at the provider.
- A Team's page can still offer Google or GitHub as project connections. A
  person who registers with one of them is not added to the Team.

### 10. No registration when membership of the Team allows managing a Project

- A new person cannot register through a team connection when the Team owns a
  Project (`NewClaimTeamAssignment` in `internal/domain/authz.go`), or has a
  viewer, editor or admin role on one (`internal/service/grant.go`). No user
  is created.
- This matters because a Team's role on a Project goes to its members
  (ADR 094 §7).
- The rule is checked when the user is created, in the same transaction as
  the membership (§8). The Team must be active at that moment.
- The rule only stops new registrations.
- A role that the Team gets later goes to every member. That includes people
  who registered through the connection. From then on, nobody new can
  register. This is accepted in the first iteration and listed as a
  limitation.
- The admin who gives the role accepts the members of the Team. ADR 094 §7
  says this for a Team of another project: that project chooses its members,
  as the admins who gave the role accepted. Here the provider chose them.
- With a platform project, this cannot happen to a customer Team, because
  only Teams of the platform project can get a role (`resolvePrincipalHome`).
  Without a platform project, it can.
- A server has no platform project when it runs without
  `platform.bootstrap_project` and without `platform.project_id`
  ([configuration](../quick-start/configuration.md#platform)). `zitadel start`
  and the hosted cloud set `platform.bootstrap_project`. A server started by
  hand or with the docker compose file has none, unless it is configured.
- The connection can still be deployed, and a returning sign-in still works.
- A grant that only gives a Team access to an app does not exist in the API
  today. So it is not part of the rule.
- A customer Team such as Acme is not affected when a platform project is
  configured. The Teams that own a Project or have a role on one are Teams of
  the platform project (`resolvePrincipalHome` in
  `internal/service/grant.go`).
- The platform project itself accepts no team connection in the first
  iteration. The server refuses to publish one there.
- Why the platform project is excluded:
  - A user who already has a Team membership gets no personal Team
    (`EnsurePersonalTeam` in `internal/service/personal_team.go`).
  - A claim attaches the claimed Project to the Team of the user's earliest
    membership (`GetPersonalTeamForUser`, `internal/service/claim.go`).
  - Say a person registers through a team connection of a developer Team.
    They get no personal Team.
  - A Project they claim later goes to that developer Team. So it goes to
    everybody who registered through the same connection.
- ADR 094 §5 already lets only operators change the sign-in configuration of
  the platform project.

### 11. Email stays unique per Project

- The default schema marks email `x-unique: "project"`
  (`packages/config/defaults/default-human-user.json`). It is enforced as
  ADR 008 and ADR 058 describe.
- Say a person's email already has an account. Then another Team's connection
  gives them no identity link and no Team membership. The sign-in ends in the
  existing `user_already_exists` outcome.
- A Project Admin can add that person to the second Team by hand
  ([#1430](https://github.com/zitadel/nextgen/issues/1430)).
- This has a cost. Bob can only sign in through Acme's provider. So whoever
  controls Acme's provider can sign in as a member of Globex's Team. The admin
  who adds Bob accepts this.
- Bob also has to start on Acme's page, because Globex's page does not offer
  Acme's connection (§6).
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

**Known limitations of the first iteration:**

- Anyone can register an email that is not in use yet, also through a
  customer's provider. This includes the email of a person at another
  customer. Acme's provider can register `ceo@globex.com` before the person
  at Globex does. That person then gets `user_already_exists` (§11).
- A person who already has an account, for example with a password, cannot
  move to the Team's connection. They do not join the Team through it (§11).
  "Existing-account linking" solves this later.
- A person who works with two customers cannot use the second customer's
  provider. Bob registered through Acme's provider, so Globex's provider gives
  him no link (§11).
- A connection file works in one Project only.
- Credentials are stored on the server before the deployment.
- A Team that changes its provider locks out its existing users. Say Acme
  moves from Okta to Entra ID. The identity links of Acme's users point to
  the old connection. Their emails already have accounts, so the new
  connection gives them no link. Editing the old file does not help, because
  the new provider sends other subject ids. "Existing-account linking" solves
  this later.
- Deactivating a Team is final (§1). A new Team needs a new connection. The
  users of the old one are locked out, as in the provider change.
- A config rollback switches a retired connection on again, and the new one
  off. People who registered through the new one cannot sign in until the
  next deployment.
- A Team's page with SSO only has nothing to click while its connection is
  off.
- A Team cannot show less than the page of an app that has its own flow
  definition (§6).
- A Project can have fewer than 50 team connections, because a release holds
  at most 50 resources. This holds until the limit of a release is raised
  (§7).
- Two releases on two origins can each have a different enabled connection
  for one Team (§7).
- Users from a team connection do not show up under the Team filter of the
  session list. ADR 060 links a session to a Team through the lifecycle owner,
  and these users are self-owned.
- The platform project accepts no team connection.
- On a server without a platform project, a role given to a Team goes to
  everybody who registered through its team connection (§10).

## Open points

- A way to switch a connection off at once, without a deployment
  ("imperative runtime disable"), stays open
  ([IdP notes](../design/idp/1-resource-model.md#open-points)), for both kinds
  of connection.
- Connection deletion stays with #1013.
- The limit of 50 resources per release is raised when the number of Teams
  needs it (§7). The new value is open. So is the cost of building a release
  with many connections, which the connection story
  ([#3414](https://github.com/zitadel/nextgen/issues/3414)) checks.
- How an app names the Team when it starts the sign-in at the OIDC
  `/authorize` endpoint. The authorization request carries no Team today
  (`internal/oauth/authorize.go`). §6 covers an app that starts the flow
  itself.
- The name of the outcome a person gets when §10 refuses the registration.
- How the check of §10 stays correct when, at the same moment, the Team gets
  a role or is deactivated.
  [#3501](https://github.com/zitadel/nextgen/issues/3501) has the same race
  for adding a member.
- What `deploy` does when the file of a team connection is removed. It could
  accept it as a second way to switch off, warn, or ask for `enabled: false`
  first. The config story decides this.

## Rejected alternatives

### A connection the customer manages through the API at runtime

Postponed. It needs its own permissions and screens. ADR 064 §1 and ADR 082 §1
mention this case.

### A list of connections on the Team resource

Teams are runtime data. Connections are configuration.

### A general `audience` field on the connection

The IdP notes already dropped it. One Team is all that is needed.

### A Team that can change later

Identity links and memberships were created for the first Team.

### Deleting the connection instead of `enabled`

Not possible yet (#1013).

### A runtime command to switch a team connection off

It stays an open point, for emergencies.

### `enabled` on a project connection

A project connection is switched off by removing its slug.

### Several enabled connections per Team

Postponed (§3).

### One slug per Team in the lists

A step takes at most 20 slugs. And every new customer would need a config
change.

### A "source" list, as ADR 081 worded it

There is only one source. A boolean is enough.

### An inherit or override flag

To show less, a Team gets its own flow definition.

### A second field next to the hint

The two could disagree.

### Finding the Team from the email domain

Teams have no verified domains.

### A step where the person picks the Team

It would show the list of customers.

### A different answer for unknown, deactivated, no connection and switched off

A caller could tell a Team that does not exist from a Team without a
connection.

### A membership on every sign-in

A removed member would come back.

### A membership from the Team context

The hint proves nothing.

### A `pending` membership that an admin approves

The provider is the proof.

### A team-owned user

The server has no way to make a Team the owner of a user (ADR 024).

### Refusing the deployment when the Team can manage a Project

Roles change later, and returning sign-ins must keep working.

### Refusing a role for a Team that has a team connection

Not in the first iteration. It only matters on a server without a platform
project (§10).

### Creating the user without the membership

The same sign-up would quietly give a different result.

### Changing how a claim picks the Team

It would make the refusal of team connections on the platform project
unneeded. But it is outside this epic.

### Linking automatically when the verified email matches

A provider that a customer runs could take over an account.

### Email unique per Team

One person would get two accounts (ADR 058).

### Linking after the person proves the existing account

Postponed as "Existing-account linking".

### A membership without a link for an existing email

It would give access to the Team because of an email that a provider run by
a customer sent.

## Documentation impact

- This change adds an amendment banner to each IdP design note. It also makes
  small changes in them: the `enabled` row and the "imperative runtime
  disable" open point of [area 1](../design/idp/1-resource-model.md), the
  provider states and the `providers` rule of
  [area 2](../design/idp/2-auth-method-selection.md), and two table rows of
  the [README](../design/idp/README.md).
- The API contract story updates the schema drafts in
  `docs/design/idp/schemas/`
  ([#3674](https://github.com/zitadel/nextgen/issues/3674)).
- The stories that build the feature change the other parts of the notes
  (validator rules, failures table, CLI journey):
  [#3414](https://github.com/zitadel/nextgen/issues/3414) (rules and lookup),
  [#3415](https://github.com/zitadel/nextgen/issues/3415) (login flow),
  [#3416](https://github.com/zitadel/nextgen/issues/3416) (registration),
  [#3417](https://github.com/zitadel/nextgen/issues/3417) (config validation),
  [#3418](https://github.com/zitadel/nextgen/issues/3418) and
  [#3419](https://github.com/zitadel/nextgen/issues/3419) (CLI).
- The docs guide ([#3422](https://github.com/zitadel/nextgen/issues/3422))
  explains §9.
- When this ADR is accepted, ADR 024 and ADR 094 §7 get an amendment note
  that points here.
