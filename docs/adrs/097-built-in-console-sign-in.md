# ADR 097: The Console Signs In Through Zitadel's Own Login, and the Platform Project Holds Only Platform Accounts

> **Status:** Proposed
> **Date:** 2026-12-08
> **Amends:**
> [Console ADR 0004](../../apps/console/docs/adrs/0004-console-deployment-modes.md)
> §1 (its 2026-11-11 amendment: who writes the platform project's sign-in
> configuration) and §2 (what bootstrap deploys),
> [ADR 094](094-project-permission-model.md) §5 (the platform project's
> configuration writes at `platform#operator`; `createProject` for a
> person's token),
> [ADR 046](046-claim-lifecycle-v2.md) §2 and §4 (who may complete a claim;
> when the personal team is created),
> [ADR 075](075-platform-operators.md) §1 (the `platform` type gains a
> relation)
> **Related:** [ADR 053](053-cross-project-principals.md) §2 and §9,
> [ADR 054](054-customer-collaboration-grants.md) §7,
> [ADR 082](082-oauth-and-oidc-server.md) §3 and §8,
> [ADR 092](092-mcp-server.md),
> [Console ADR 0003](../../apps/console/docs/adrs/0003-console-authentication.md)

## Context

The reserved platform project (Console ADR 0004 §1) holds the people who use
the platform: their accounts, their teams, and the configuration that signs
them in to the Console, the CLI and the MCP endpoint. The server deploys that
configuration itself at every seeding (`internal/bootstrap/platform`), as a
release built from what the binary ships, so an upgrade's login goes live
with the upgrade.

Three things about it are still open.

**The Console's sign-in can be configured into not working.** The platform
project is a project like any other. Since ADR 094 §5, a platform operator
may publish its flow definitions, schemas, policies, identity providers and
applications, and deploy a release over the one the server built. A release
that signs nobody in locks every operator out of the Console, and of the CLI
and MCP endpoint that sign in on the same issuer. The next seeding repairs it
only if the server is upgraded in between (`deployedByNewerBuild`); a restart
of the same build leaves the broken release live. Nothing short of a database
edit gets an operator back in.

**Being a platform account carries rights of its own.** Every active account
in the platform project can create a project owned by its personal team
(ADR 094 §5), complete a claim (ADR 046 §2), and gets a personal team at
sign-up (ADR 046 §4). With open sign-up on the hosted cloud that is the
product. On a self-hosted deployment it means anyone who can register on the
platform project can create projects on it, and an operator has no way to say
"these people may sign in to the Console, but not start projects".

**Where an application's own users belong.** A self-hoster with one
application asked whether that application could sign its users in to the
platform project, to run one directory instead of two. The paths already
answer no: `/projects/<platform>/{users,teams,sessions}` is refused and the
platform's accounts live under `/platform/...`. That was decided, not
written down.

### How other identity servers do it (checked 2026-12-08)

- **Keycloak** keeps administrators in the `master` realm and tells
  operators to put no applications or users of their own there; application
  users live in realms of their own. Each realm has its own flows, so changing
  an application realm's login never touches the admin login, but the master
  realm's own flow can still be misconfigured. `kc.sh bootstrap-admin` (since
  Keycloak 26) creates a temporary administrator to recover.
- **authentik** keeps administrators and users in one directory; the admin
  interface signs in through the same flow as everyone else, so a broken flow
  or stage locks administrators out. The documented recovery is
  `ak create_recovery_key <minutes> <user>`, which prints a one-time sign-in
  link.
- **Ory**: self-hosted Kratos has no administrator accounts (its admin API is
  protected by the network); on Ory Network, console accounts are separate
  from the projects' identities.

Our platform project is Keycloak's master realm. Both Keycloak and authentik
let the administrators' login be broken and then hand out a CLI to get back
in. This ADR goes one step further: the Console's login cannot be broken
through the API, and a recovery command remains for what the API cannot
cause (a lost passkey, a deleted last operator account, a database restored
from before an operator existed).

## Decision

### 1. The platform project's sign-in is built in

The sign-in of the platform project is part of the server, like the Console
it serves. The binary ships it; the API does not write it.

- **What is built in:** the platform user schema, the login flows it ships, the policies the
  server ships for the platform project (password, sign-up, client
  admission), the platform issuer's OAuth settings, and the origins the
  Console signs in from. These are what `platform.EnsureDeployed` builds today.
- **Nobody writes it through the API, operators included.** On the platform
  project the API refuses `publishFlowDefinition`, `publishSchema`,
  `publishPolicy`, `publishBranding`, `publishIdp`, `publishApplication`,
  `rotateApplicationClientSecret`, `createRelease`, `buildRelease`,
  `createDeployment`, `rollbackDeployment`, `revokeRelease`, previews,
  variables, and origin writes, with `403` and a code of its own
  (`platform.sign_in_built_in`) whose message says the setting is server
  configuration. This replaces ADR 094 §5's rule that these writes ask
  `platform#operator` on the platform project, and Console ADR 0004 §1's
  (amendment of 2026-11-11) that they ask its `admin`.
- **Reads stay.** An operator can still read the platform project's
  releases, flows and policies, and the Console can show them, read-only,
  with the note that they come with the server.
- **The server's release is the only one.** A seeding deploys the binary's
  sign-in whenever what is live differs from it, whatever built the live
  release. Two servers of different builds side by side in a rollout keep
  today's rule: the newer build's release wins, and an older binary leaves it
  alone.
- **What a deployment may change goes in server configuration**, as typed
  settings the server validates when it starts, never as a flow or a policy
  document. Today that is `oauth.enabled`, `oauth.client_document_hosts` and
  `oauth.first_party_clients` (ADR 082), and §3's
  `platform.self_service`. Each later addition (staff SSO through an identity
  provider, branding of the Console's login) is a setting the built-in flow
  renders **beside** its own path, never instead of it: an added identity
  provider is one more way in, and email with a password or passkey stays.
  A setting the server cannot apply is a startup error, not a login nobody
  can pass.

The storage form does not change: the server still builds a release and
deploys it, so sessions, events and the OAuth server read the platform
project as they read any project. What changes is who may write it.

### 2. A recovery command as the backstop

The server binary gains `recover`, run with the deployment's configuration
and master key, the same root of trust as `platform.operators` (ADR 075 §4)
and `seed`:

```sh
nextgen recover --config <file> --user <user id or email> [--valid 10m]
```

It:

1. redeploys the built-in sign-in of §1, as a seeding of the same build would;
2. checks that the named account exists and is active in the platform
   project, and refuses otherwise, naming `--user-file` and `seed` for
   creating one;
3. prints a single-use sign-in link for that account, valid for `--valid`
   (default 10 minutes, at most 1 hour). Its secret is 256 random bits,
   stored only as a hash, and consumed on first use.

Following the link signs the account in with a session whose factor is
`recovery`. The session has a short absolute lifetime (1 hour) and its first
screen asks the person to set a new password or register a passkey. Using
the link writes `session.recovered` in the platform project, and every event
of that session carries the factor, so a customer of an operator sees a
recovery the way ADR 075 §5 lets them see an operator.

`recover` grants nothing. Operator rights still come only from
`platform.operators`; an account the command signs in holds what it held
before.

### 3. A platform account grants nothing until a role does

Signing up to the platform project, or being invited to it, makes an
account: someone who can sign in to the Console, read their own profile,
answer invitations, and be granted a project by that project's admins
(ADR 053 §2). It no longer lets them create or claim a project.

```text
type platform
  relations
    define operator: [user]
    define project_creator: [user, team#member] or operator
```

- **`project_creator` on the platform** is what `createProject` for a
  person's token and `completeProjectClaim` ask for. Operators hold it.
- **`platform.self_service`** decides who else does:
  - `on`: every active account of the platform project holds it. The
    resolver reads it as implied, as ADR 075 §1 reads `project.platform`, and
    writes no row per account. It is the hosted cloud's setting.
  - `off`: only accounts and teams granted `project_creator` hold it.
    Admins of the platform project grant it, through the grants API on the
    `platform` object; granting it gives access to no existing project, so it
    is not an escalation path of ADR 094's table. It is the self-hosted
    default.
- **The anonymous `createProject`** (the cloud's create-then-claim, ADR 046)
  is served only where `platform.self_service` is `on`; elsewhere
  `createProject` asks a credential.
- **The personal team is created when it is first needed**, at a person's
  first create or claim, not at sign-up. ADR 046 §4's rules for its name
  (deterministic per user, distinct between users) keep two racing first
  uses converging on one team.
- **The Console** shows "Create project" from the effective-permission read
  (ADR 094 §10) on the platform object, and a person without the right sees
  that an admin grants it.

### 4. Applications sign their users in to a project of their own

The platform project holds the accounts that use the platform: operators,
customers' developers, and anyone a customer invites to a project. An
application's own users always go in a project of their own, created like
any other. Keycloak's guidance for its master realm is the same.

This is what makes §1 and §3 hold:

- the platform project admits no application and no origin beyond the
  server's own (§1), so no application can sign anyone in to it, and a
  platform account never becomes an application's user by accident;
- its sign-up is the Console's sign-up, so an application's open sign-up
  never opens the Console;
- the platform's accounts keep their own paths (`/platform/users`,
  `/platform/teams`, `/platform/sessions`, `/platform/me`), and
  `/projects/<platform>/{users,teams,sessions}` keeps answering
  `req.not_found` naming them.

`zitadel start` and the docs create the application's project next to the
platform project. A self-hosted deployment that still runs on Console ADR
0004 §2's first-created fallback (no platform project) is unchanged until
that fallback retires; once it does, the deployment's operators sign in to
the platform project and its application keeps its own project.

## Consequences

### Positive

- No API call, by anyone, can lock the operators out of the Console, the CLI
  or the MCP endpoint, and an upgrade's login always goes live.
- Losing the last way in (a passkey, a password manager) has a documented
  answer that needs the deployment's secrets, not a database edit.
- A self-hoster decides who may start projects. The hosted cloud keeps
  self-serve sign-up exactly as it is.
- The split between platform accounts and application users is enforced in
  three places (paths, origins and applications, sign-up), not in the docs
  only.

### Negative / Risks

- Operators lose the ability to customize the Console's login through the
  API (an identity provider for staff, branding). Each comes back as a
  server setting (§1), one at a time.
- The ADR 094 §5 work that opened the platform project's configuration to
  operators is partly withdrawn.
- A recovery link is a bearer for an account for up to an hour. It is
  printed on the operator's terminal; whoever can run `recover` can already
  read the database.
- `platform.self_service` defaults differ between the hosted cloud and a
  self-hosted server; the configuration reference says so.

## Rejected alternatives

### Refusing a platform deployment that would sign nobody in

A dry-run of the flows on deploy. A flow that passes the dry-run can still
fail on a live identity provider or a policy that reads the request, so it
narrows the hole without closing it, and it costs a flow simulator.

### Letting a self-hoster put an application's users in the platform project

One directory instead of two. It puts every application user one grant away
from any project (ADR 053 §2), makes the application's sign-up the Console's,
and lets an application's login change break the Console's. Considered on
2026-12-08 and declined: the application gets its own project.

### Recovery through an environment variable that resets a password

`KEYCLOAK_ADMIN`-style variables apply at every start and sit in deployment
configuration long after the incident. A command that prints a one-time
link leaves nothing behind.

## Implementation

1. §1: refuse the platform project's configuration writes
   (`requirePlatformConfigurationAdmin` becomes a refusal), and redeploy the
   built-in sign-in at seeding whenever the live release differs.
2. §3: the `project_creator` relation in all three dialects and the
   resolver, `platform.self_service`, the gates on `createProject` and
   `completeProjectClaim`, and the lazy personal team.
3. §2: `nextgen recover`, the `recovery` factor and `session.recovered`.
4. Console: the read-only platform sign-in screens and the "Create project"
   gate.

## Documentation impact

- Console ADR 0004 §1 and §2, ADR 094 §5, ADR 046 §2 and §4 and ADR 075 §1
  point here.
- The configuration reference documents `platform.self_service`; the cloud
  runbook sets it `on`.
- A runbook page for `nextgen recover`.
