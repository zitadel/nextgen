# ADR 097: Team Connections

> **Status:** Proposed
> **Date:** 2026-12-07
> **Context:** Enterprise SSO: one OIDC provider per customer Team
> ([#3354](https://github.com/zitadel/nextgen/issues/3354),
> [#3408](https://github.com/zitadel/nextgen/issues/3408)).
> **Builds on:** [ADR 081](081-customer-hosted-login-and-oidc-provider.md)
> §11. It names the mechanism and leaves the team-scoped connection and the
> step field to the IdP design. This ADR settles both and leaves the text of
> ADR 081 unchanged.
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
with Okta or Entra ID, Globex with another one. Maya works at Acme and should
sign in to the customer's app through Acme's provider. Bob works with Acme and
with Globex.

What exists today:

- A connection belongs to the Project. A user schema lists connection slugs in
  `x-auth-methods.sso.providers`. An SSO step lists slugs in
  `sso_providers`, at most 20 per step.
- A first sign-in through a provider creates a user with no Team
  (`CreateLinked` in `internal/service/flow_sso_identity_resolver.go`).
- `hint.team_id` on `POST /flows` only picks the flow definition
  (`audienceScore` in `internal/flowengine/entry_definition.go`). It is not
  stored on the flow state.
- A connection has no field that switches it off, and it cannot be deleted
  ([#1013](https://github.com/zitadel/nextgen/issues/1013)).

So a Project cannot offer Acme's provider to Acme's people only, and a person
who signs in through it does not join Acme's Team.

### Answered by product

Product answered two questions on 2026-11-30 on #3354
([comment](https://github.com/zitadel/nextgen/issues/3354#issuecomment-7274798714)):

- The existing-email rule (§11) stays in the first iteration. Bob, who
  registered through Acme's provider, cannot sign in through Globex's
  provider because his email matches. An admin can add him to the Globex Team.
  "Existing-account linking" is a follow-up with its own priority.
- Each Project gets its own Team and its own connection, so a development
  Project and a production Project each hold their own. `deploy` and
  `deploy --dry-run` name each skipped connection and the reason (§1).

## Decision

### 1. A team connection is a connection file that names one Team

- The connection document gets an optional `team_id`: the literal id of a
  Team of the same Project. A connection with a `team_id` is a team
  connection. A connection without one is a project connection.
- The value never changes after the first publish. A revision cannot add,
  change or remove it, so a project connection never becomes a team
  connection, and a team connection never becomes a project connection.
  `team_id` joins the fields that are fixed for the life of a connection
  (`protocol`, `subject_claim`, `oidc.issuer`, see
  `IDPConnectionImmutableFieldsChanged` in `internal/domain/idp_connection.go`).
- Team connections share the slug namespace of the Project.
- The name is `team_id`. ADR 024 says a resource takes `team_id` only where
  membership is its natural relation to a Team. A connection has one relation
  to a Team only, and that relation creates memberships (§8), so the name
  cannot be read two ways.
- A connection whose Team does not exist in the Project is not published.
  The server refuses the publish, and `deploy` does not send the file.
  `deploy` and `deploy --dry-run` name each skipped connection and the reason.
  This makes one config folder usable for a development Project and a
  production Project: Acme's production connection is skipped in
  development, because its Team does not exist there. "Does not exist" means
  that the Project has no Team with this id. A deactivated Team exists. The
  folder holds the connections of all Projects side by side, each with its
  own slug. A later deployment publishes a skipped connection once the Team
  exists.
- A connection whose Team is deactivated stays deployed and offers nothing at
  sign-in. `deploy` prints a warning. Deactivation is final: a deactivated
  Team cannot be activated again (`DeactivateTeam` in
  `internal/storage/dialect/postgres/team.go`; no service function reactivates
  a Team).

### 2. `enabled` switches a team connection off

- `enabled` is an optional boolean, default `true`. It is valid only together
  with `team_id`. `deploy` and the server reject it on a project connection.
- A project connection is switched off by removing its slug from the schema
  and the flow, as today.
- The IdP notes called an `enabled` field "Not planned"
  ([area 1](../design/idp/1-resource-model.md#deferred-and-cut-fields)), and
  an open point there says a disable must never be a configuration field.
  This ADR answers both: `enabled` is the planned way to retire or replace the
  provider of one Team. It is not the emergency switch. The open point
  "imperative runtime disable" stays open, for both kinds of connection.
- Accepted cost: the field ships with a deployment, and a config rollback
  switches a retired connection on again.
- A connection cannot be deleted today. #1013 decides deletion.

### 3. At most one enabled connection per Team, in the first iteration

A Team may have several connections, for example an old one that is switched
off. At most one of them has `enabled: true` in one release. The build of a
release refuses two enabled connections for one Team. This is a
first-iteration rule agreed with product. Several enabled connections per Team
is postponed, not rejected.

### 4. One switch in the user schema and one on the SSO step

- The user schema gets `x-auth-methods.sso.team_connections` (boolean). The
  SSO step gets `sso_team_connection` (boolean).
- This ADR decides four names: `team_id`, `enabled`, `team_connections` and
  `sso_team_connection`.
- A team connection is offered only when both switches are on: the schema of
  the user allows it and the step shows it.
- A team connection is offered through the two switches, not through a slug
  in `providers` or `sso_providers`.
- With `sso.enabled: true`, the slot has a non-empty `providers`, or
  `team_connections: true`, or both. This replaces the rule "providers is
  required and non-empty" of
  [area 2](../design/idp/2-auth-method-selection.md#providers-and-enabled-must-agree).
  The argument there against "absent means all" still holds, because the
  switch is an explicit choice per schema.
- A slot with `enabled: false` carries neither `providers` nor
  `team_connections`.
- The split follows ADR 070: the schema says what is allowed, the flow says
  what is shown.
- In the structure rules of a step, the switch counts like a non-empty
  `sso_providers` list. This includes the rule that an SSO step defines its
  outcome transitions.
- ADR 081 §11 spoke of a "source" field on the step. With one source, a
  boolean is enough.

### 5. A step with only the switch is valid

- When no team connection can be offered, the engine shows the step without
  the provider button. `buildStep` in `internal/flowengine/render.go` already
  returns a step whose fields, actions and providers are empty, and it already
  removes a provider button after a sign-in collision. No new engine behaviour
  is needed.
- `deploy` warns about a step whose only input is the switch.
- Consequence: a Team can have an SSO-only page through its own flow
  definition (`audience.team_ids`). While that Team's connection is off, the
  page has nothing to click.

### 6. The Team context is `hint.team_id`, kept for the whole flow

- The app names the Team when it starts the sign-in. The server stores it on
  the flow.
- The step never says why no team connection is offered. With the same flow
  definition, the answer is the same when the Team is unknown, the Team is
  deactivated, the Team has no connection, or its connection is switched off.
  A caller cannot tell these four cases apart from the step.
- The choice of the flow definition does not look at the Team's status. A
  definition that names a Team id in `audience.team_ids` is chosen for that id
  also when the Team is deactivated (`audienceScore`).
- The Team's page shows the Team's provider next to the usual methods of the
  flow definition. There is no inherit or override flag. A flow definition for
  that Team (`audience.team_ids`) is the way to show less. An app's flow
  definition wins over a Team's (`audienceScore` scores an app match above a
  Team match). A sign-in for an authorization request carries the application
  of its client, when the client belongs to one (`internal/api/flow.go`), so
  a Team cannot show less than the page of such an app.
- Starting a team connection is refused when the connection's Team differs
  from the flow's Team context, or the flow has none. This check keeps the
  Team context and the connection consistent. It does not authorize anyone,
  because the caller chooses the hint. What a person can reach is decided by
  the provider (§9) and by §10.
- The hint comes from the app's page. It is a routing value, not a proof: the
  [flow engine guide](../design/flowengine/flow-engine-guide.md) already says
  audience hints are routing suggestions, not a security boundary.

### 7. A team connection follows the release

- A release carries the revision of each connection it contains (`Pointers`
  of `Release` in `internal/domain/release.go`). A sign-in finds the Team's
  enabled connection among the connections of the release its request uses.
- The one-per-Team rule of §3 is checked inside one release, not at each
  single publish. So a provider change ships as one deployment: old connection
  off, new one on.
- A team connection enters a release when the bundle of the deployment
  carries its file (`Build` in `internal/service/release_build.go`). Nothing
  names it by slug, so no reference adds it (`autoPinReferences`). Each
  deployment therefore carries all team connection files of the Project.
- A file that is removed is not in the next release, so its connection is no
  longer offered. The connection and its identity links stay on the server
  (#1013).
- A release pins at most 50 resources (`maxReleasePointers` in
  `internal/service/release_build.go`). Each team connection is one of them,
  also a switched-off one. So a Project holds fewer than 50 team connections
  today (see Open points).
- The rule of §3 holds per release. A Project can serve two releases at the
  same time on two origins (ADR 035, amendment of 2026-10-08). Each can then
  have a different enabled connection for the same Team.
- A sign-in that started before a switch-off finishes. The attempt keeps the
  revision it started with
  ([area 1, Referencing by Slug](../design/idp/1-resource-model.md#referencing-by-slug)),
  and `enabled` is not checked again at the callback. The rule of §10 and the
  status of the Team are checked when the user is created (§8).

### 8. Only a registration through the team connection creates the membership

- The Team is read from the connection, never from the Team context.
- The membership is a plain active row, written in the same transaction as
  the user and the identity link.
- The user and the membership are written the same way as `POST /users` with
  `team_id` writes them (`CreateUserInput.TeamID` in
  `internal/service/user.go`). No caller's role is checked: §10 takes the
  place of that check. Writing the user this way has one known effect: a
  property marked `x-unique: "team"` is unique inside that Team
  (`CreateUser.AttributeTeamScope` in `internal/domain/user.go`). A later
  `PATCH` scopes a new team-unique value by the lifecycle owner, which is
  Project-wide for these users (`NewPatchUser` in `internal/domain/user.go`).
- A returning sign-in creates no membership. A member that a Project Admin
  removed stays removed. This holds as long as the user exists. If the user
  is deleted, the next sign-in through the connection is a new registration.
  Blocking a person is done at the provider.
- A registration with a password, or through a project connection, creates no
  membership, also when the flow has a Team context.
- The user is self-owned. Lifecycle ownership has no write path today
  (ADR 024), and this ADR does not introduce a third lifecycle owner.
- ADR 024 says that "enterprise directory/SCIM provisioning for one customer
  tenant normally creates team-owned users". Its lifecycle table lists "JIT
  provisioning" as a typical source of a team-owned user.
  [ADR 060](060-session-team-lifecycle-join.md) reads this as covering that
  tenant's SSO too. A sign-up through a team connection is such a case and
  still gives a self-owned user. Directory and SCIM provisioning are not
  changed by this ADR.
- This is one more way to a membership, next to the two that ADR 094 §7
  lists. §10 is what
  keeps the rule of that section.

### 9. The provider decides who joins the Team

- A company provider, such as Acme's Okta or Entra ID, admits Acme's people
  only.
- A public provider admits anyone with an account. As a team connection it
  lets anyone join the Team, unless the client registered at the provider is
  limited (for example, a Google client limited to one Workspace).
- Zitadel has no field that limits a connection to an email domain or a claim
  value. This is how the model works, not a defect: limiting who can sign in
  is done at the provider.
- A Team's page can still offer Google or GitHub as project connections. A
  person who registers with one of them is not added to the Team.

### 10. No registration when membership of the Team allows managing a Project

- A new person cannot register through a team connection when the Team owns a
  Project (`NewClaimTeamAssignment` in `internal/domain/authz.go`) or has a
  viewer, editor or admin role on one (`internal/service/grant.go`). No user
  is created. A Team's role on a Project reaches its members (ADR 094 §7).
- The rule is checked when the user is created, in the same transaction as
  the membership (§8). The Team must be active at that moment.
- The rule stops registrations only. A role that the Team gets later reaches
  every member, also those who registered through the connection, and from
  then on nobody new can register. ADR 094 §7 says of a Team of another
  project with a role that its own project chooses its members, as the
  granting admins accepted. Here the provider chooses them, and the admin who
  gives the role accepts that. With a platform project this cannot happen to
  a customer Team, because only Teams of the platform project can get a role
  (`resolvePrincipalHome`). Without a platform project it can.
- The connection can still be deployed, and a returning sign-in still works.
- A grant that only gives a Team access to an app does not exist in the API
  today, so it is not part of the rule.
- A customer Team such as Acme is not affected when a platform project is
  configured. Owning Teams and granted Teams live in the platform project
  (`resolvePrincipalHome` in `internal/service/grant.go`).
- The platform project itself accepts no team connection in the first
  iteration. The server refuses to publish one there.
- Reason for the platform project: `EnsurePersonalTeam`
  (`internal/service/personal_team.go`) creates no personal Team for a user
  who already holds a Team membership. A claim attaches the claimed Project to
  the Team of the user's earliest membership (`GetPersonalTeamForUser`,
  `internal/service/claim.go`). So a person who registered through a team
  connection of a developer Team would get no personal Team. A Project they
  claim later would go to that developer Team, and to everybody who
  registered through the same connection.
- ADR 094 §5 already limits the sign-in configuration of the platform project
  to operators.

### 11. Email stays unique per Project

- The default schema marks email `x-unique: "project"`
  (`packages/config/defaults/default-human-user.json`), enforced as ADR 008
  and ADR 058 describe.
- A person whose email already has an account gets no identity link and no
  Team membership through another Team's connection. The sign-in ends in the
  existing `user_already_exists` outcome.
- A Project Admin can add that person to the second Team by hand
  ([#1430](https://github.com/zitadel/nextgen/issues/1430)).
- This has a cost. Bob's only way to sign in is Acme's provider, so whoever
  controls Acme's provider can sign in as a member of Globex's Team. The admin
  who adds Bob accepts this. Bob also has to start on Acme's page, because
  Globex's page does not offer Acme's connection (§6).
- "Existing-account linking", where the person first proves the existing
  account, is a follow-up.
- The Team context does not open the Team-scoped identifiers that ADR 058
  lists under "Revisit later".

## Consequences

### Positive

- A new customer needs one connection file and a deployment. The schema and
  the flow do not change.
- No new login UI: the Team's provider is one more button on a step the login
  already renders.
- Team membership follows the provider: who signs up through Acme's provider
  joins Acme's Team.
- Existing project connections work as before.

### Negative / Risks

**Known limitations of the first iteration:**

- Anyone can register an email that is not in use yet, also through a
  customer's provider. This includes the email of another customer's person.
  Acme's provider can register `ceo@globex.com` before the person at Globex
  does, and that person then gets `user_already_exists` (§11).
- A person who already has an account, for example with a password, cannot
  move to the Team's connection and does not join the Team through it (§11).
  "Existing-account linking" solves this later.
- A person who works with two customers cannot use the second customer's
  provider. Bob registered through Acme's provider, so Globex's provider gives
  him no link (§11).
- A connection file works in one Project only.
- Credentials are stored on the server before the deployment.
- A Team that changes its provider (Acme moves from Okta to Entra ID) locks
  out its existing users. Their identity link points to the old connection.
  Their email already has an account, so the new connection gives no link.
  Editing the old file does not help, because the new provider sends other
  subject ids. "Existing-account linking" solves this later.
- Deactivating a Team is final (§1). A new Team needs a new connection, and
  the users of the old one are locked out as in the provider change.
- A config rollback switches a retired connection on again and the new one
  off. People who registered through the new one cannot sign in until the
  next deployment.
- A Team's SSO-only page has nothing to click while its connection is off.
- A Team cannot show less than the page of an app that has its own flow
  definition (§6).
- A Project holds fewer than 50 team connections, because a release pins at
  most 50 resources (§7).
- Two releases on two origins can each have a different enabled connection
  for one Team (§7).
- Users from a team connection do not appear under the Team filter of the
  session list. ADR 060 joins a session to a Team through the lifecycle owner,
  and these users are self-owned.
- The platform project accepts no team connection.

## Open points

- Whether a slug of a team connection in `providers` or `sso_providers` is a
  validation error, and what the engine does with such a slug, is decided
  with the config story and the flow story. If such a slug were allowed, the
  connection would be offered without a Team context to everybody who sees
  the step.
- Imperative runtime disable stays open
  ([IdP notes](../design/idp/1-resource-model.md#open-points)), for both kinds
  of connection.
- Connection deletion stays with #1013.
- The cap of 50 resources per release (§7). Before more than a few dozen
  Teams use the feature, either the cap changes or team connections stop
  counting against it. This ADR does not decide which.
- Whether giving a role to a Team that has a team connection is refused, or
  shown with a warning (§10).
- How an app that starts the sign-in at the OIDC `/authorize` endpoint names
  the Team. The authorization request carries no Team today
  (`internal/oauth/authorize.go`). §6 covers the app that starts the flow
  itself.
- The name of the outcome a person gets when §10 refuses the registration,
  and how the check stays correct when a role is given or the Team is
  deactivated at the same moment.
  [#3501](https://github.com/zitadel/nextgen/issues/3501) has the same race
  for adding a member.
- What `deploy` does when the file of a team connection is removed: accept it
  as a second way to switch off, warn, or ask for `enabled: false` first.
  Decided with the config story.

## Rejected alternatives

### A connection the customer manages through the API at runtime

Postponed. It needs its own permissions and screens. ADR 064 §1 and ADR 082 §1
name the case.

### A list of connections on the Team resource

Teams are runtime data. Connections are configuration.

### A general `audience` field on the connection

The IdP notes already cut it. One Team is all that is needed.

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

A step takes at most 20 slugs, and every new customer would need a config
change.

### A "source" list, as ADR 081 worded it

Only one source exists. A boolean is enough.

### An inherit or override flag

A Team's own flow definition is the way to show less.

### A second field next to the hint

The two could disagree.

### Finding the Team from the email domain

Teams have no verified domains.

### A step where the person picks the Team

It would list the customers.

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

Lifecycle ownership has no write path (ADR 024).

### Refusing the deployment when the Team can manage a Project

Roles change later, and returning sign-ins must keep working.

### Creating the user without the membership

The same sign-up would give a different result, without a word.

### Changing how a claim picks the Team

It would replace the refusal of team connections on the platform project, but
it is outside this epic.

### Linking automatically when the verified email matches

A provider that a customer runs could take over an account.

### Email unique per Team

One person would get two accounts (ADR 058).

### Linking after the person proves the existing account

Postponed as "Existing-account linking".

### A membership without a link for an existing email

It would give Team access because of an email that a customer-run provider
sent.

## Documentation impact

- This change adds an amendment banner to each IdP design note and small
  inline changes: the `enabled` row and the "imperative runtime disable" open
  point of [area 1](../design/idp/1-resource-model.md), the provider states
  and the `providers` rule of
  [area 2](../design/idp/2-auth-method-selection.md), and two table rows of
  the [README](../design/idp/README.md).
- The schema drafts in `docs/design/idp/schemas/` are updated by the API
  contract story ([#3674](https://github.com/zitadel/nextgen/issues/3674)).
- The other passages of the notes (validator rules, failures table, CLI
  journey) are changed by the stories that implement them:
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
