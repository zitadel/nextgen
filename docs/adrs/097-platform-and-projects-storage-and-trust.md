# ADR 097: Platform and Projects — Storage and Trust Boundary

> **Status:** Proposed. Amended 2026-12-14: cells ask the control plane
> over HTTP, and no cell region holds a copy of its database (§4–§7).
> **Date:** 2026-12-08
> **Context:** Where the platform's data and a customer project's data live
> when a deployment runs a control plane and regional cells, which of the two
> owns the access people of the platform have to a project, and what a cell
> may know of the platform.
> **Amends:** [ADR 053](053-cross-project-principals.md) §2 (where a grant to
> a platform-homed principal is written) and §8 (where its audit event is
> written); decision
> D42 in the [design decisions log](../design/decisions.md) (the platform project in a deployment with cells).
> **Related:** [ADR 098](098-cell-platform-credential-checks.md) (how a cell checks platform credentials),
> [ADR 099](099-platform-paths.md) (the platform's own paths),
> [ADR 029](029-cryptography-secrets-and-key-lifecycle.md), amendment of
> 2026-12-08 (keys per component),
> [ADR 033](033-internal-permission-management.md),
> [ADR 046](046-claim-lifecycle-v2.md),
> [ADR 075](075-platform-operators.md),
> [ADR 094](094-project-permission-model.md), decisions D93, D94, D95 and D97.

## Context

Most deployments are one server with one database. The platform project
(the accounts that use the console, the CLI and MCP) and every customer
project live in the same tables, and nothing in this ADR changes that case.

The hosted cloud adds data residency. A customer picks a residency when
creating a project, and the project's data is stored in a cell inside that
jurisdiction: a server with a database of its own. A control plane owns the
platform. A cell asks the control plane over HTTP who a platform account is
and whether it may act on a project (ADR 098). The first build replicated
the control plane's database read-only to every region instead, so a cell
could check that next to the request; that was given up on 2026-12-14.

The first build of that shape answered three questions without recording
them:

- **Is the platform a project?** The code kept it one, and also kept a
  full `projects` row in the control plane (a stub, with its own keys,
  name and origins) for every project a cell holds. Cells seeded a
  platform project of their own.
- **Who owns a platform account's access to a customer project?** The
  grants, members, invitations and claim of a cell's project stayed in the
  control plane. ADR 053 §2 says a grant is "created, changed, revoked, and
  audited in the same database partition as the protected resources". With
  cells that partition is the cell, so the build contradicts the ADR.
- **What may a cell know of the platform?** A cell read the control plane's
  copy with `pg_read_all_data`, held the master key that unwraps the
  platform's keys, and could sign a hop for any other cell. Through the
  hosted cloud's shared environment, every function also held every
  database URL.

A review of the design on 2026-12-08 recommended separating the platform
from projects at four layers (paths, storage, process and trust) while
keeping the platform a project inside the engine. This ADR records that and
what has been decided since.

## Decision

### 1. The platform stays a project

The platform is a project in the same tables and the same engine: sign-in
flows, passkeys, factors, identity providers, schemas and sessions work for
it as for any project. Making it something else needs a second identity
engine, or a fork of the first, and breaks the single-server case, where one
engine on one database is the point.

D42 already says the platform "is not one of the projects: it is the root"
and "it is still a project". This ADR keeps both. The separation happens
around it:

| Layer   | What separates the platform from projects                                                               | Where     |
| ------- | ------------------------------------------------------------------------------------------------------- | --------- |
| Paths   | The platform has its own paths, and a project path never names it                                       | ADR 099   |
| Storage | The control plane's database holds the platform and a registry; a cell holds customer projects only    | §2        |
| Access  | Platform access and project authorization are two things, with two names and two owners                | §3, §4    |
| Process | The control plane is an app of its own; a cell serves its projects when the control plane is down      | §5        |
| Trust   | A cell holds no platform key, and signs and verifies with keys of its own                              | §6, ADR 098, ADR 029 |

### 2. Storage: the control plane holds the platform and a registry

Every database has `project_registry`, one entry per project it knows
(D94).

- **One server.** The database holds the platform project and every
  customer project. A project's entry is written active in the same
  transaction that creates the project, so nothing changes for this case.
- **Control plane with cells.** The control plane's database holds the
  platform project, its accounts, sessions, tokens and keys, platform access
  (§3), and one registry entry per customer project: the cell, the
  jurisdiction, the name, the origins and a state (`reserving`, `active`,
  `abandoning`). It holds no `projects` row, no keys and no configuration of
  a cell's project. A create reserves the entry, asks the cell to create the
  project under the id the control plane minted, and activates the entry
  with the owner's access in one transaction; a sweeper settles what a
  failure left (D94).
- **A cell.** A cell's database holds its customer projects and nothing of
  the platform: no platform project row, no platform account. A cell
  answers the project record, and reports a rename or an origin change back
  to the registry.

This amends D42 for a deployment with cells: the platform project is a row
of the control plane's database only, and a cell has no root.

### 3. Platform access and project authorization are two things

They answer different questions and must never read as one:

|                  | Platform access                                                       | Project authorization                                                 |
| ---------------- | --------------------------------------------------------------------- | --------------------------------------------------------------------- |
| Question         | Which platform account or team may administer this project            | What may a user of the customer's application do                      |
| Used by          | The customer's developers and operators, in the console, CLI and MCP  | The customer's application, at run time                               |
| Words            | Members (the read-only list of who can act on a project) and roles (what is added or removed), invitations, claim | Grants, policies, permission checks                    |
| Lives in         | The control plane; a cell asks it (ADR 098)                           | The project's cell                                                    |

The vocabulary is a product decision of 2026-12-08: "members" stays the
read-only list, and what is added or removed is a role. The API, the
console and MCP tool names follow it. "Grant" stays the word for project
authorization, the product customers build on.

### 4. Platform access lives in the control plane

The roles, invitations and claim of a project, cell or not, are written in
the control plane's database, and a cell asks the control plane whether a
platform account may act (ADR 098). A cell never writes them; a write that
enters a cell is relayed to the control plane. Their paths stay
under the project, `/api/v1/projects/{project_id}/...` (ADR 099 §3).

Reasons: an account's projects are listed from one place, there is one
writer for who may act on what, and a cell needs no write path to the
platform.

**Amends ADR 053 §2.** Its rule that a grant is created, changed, revoked
and audited in the protected project's partition holds for one server,
where there is one partition. With cells, a role assignment whose principal
is homed in the platform project is written in the control plane's
database, not the cell's. ADR 033's consistency invariant still holds,
since the control plane is that assignment's only writer. Its residency
invariant does not cover platform access: platform access is platform data
(§7).

**Amends ADR 053 §8.** An action a platform account takes on a project's
resources (a flow, a schema, a user) is recorded in the project's cell, as
before, with `project_id` the protected project. An action on platform
access itself (a role assigned or removed, an invitation created or
answered, a claim) is recorded by the control plane in its own events. Open:
whether the control plane also writes that event into the project's cell, so
the project's own event list shows who gained or lost access (see Open
questions). Until that is decided, the project's events in a cell do not
show access changes; the platform's events do.

### 5. Process: the control plane is an app of its own

The control plane is its own app, with its own database connection, caches
and workers. Where the hosted cloud runs it in the same function as the
lead region's cell, the cell keeps serving its own projects when the
control plane cannot start, and the control plane's requests get 503 while
it is built again. The other way round as well: while a cell cannot start
(its database down), the control plane serves and the cell routes what is
the control plane's or another cell's; the cell's own projects get 503
until it is built. Every other region relays the control plane's requests
to the lead. No region answers the platform's reads from a copy: that was
built (runbook: [Platform reads in every
region](../runbooks/cloud.md#platform-reads-in-every-region)) and goes with
the copy (decided 2026-12-14), together with the queue that carried those
reads' events to the lead.

A separate deployment per component, and a lead that follows the database
writer, wait for production cells.

### 6. Trust: a cell knows only what it checks with

The boundary between the control plane and a cell is:

- **Reads.** A cell has no login on the control plane's database. It asks
  the control plane, which answers only about the credentials it is shown
  and the projects the registry places in that cell (ADR 098).
- **Keys.** A cell's platform side holds no platform key. A platform
  session token is opaque and checked by its row, and a signing key's public
  half is stored in the clear, so a cell verifies without unsealing anything
  (D95). Each component has keys of its own (ADR 029, amendment of
  2026-12-08).
- **Signatures.** What one component tells another (a hop, a create, an
  abandon, a claim question, a queued event) is signed by the sender and
  checked by the receiver. Today that is an HMAC keyed from one shared
  secret; ADR 029's amendment moves it to Ed25519 keys per component.
- **Secrets.** Each component gets only its own secrets: its master key,
  its database URLs, its private signing key. The hosted cloud feeds every
  region's function from one environment today, so this boundary is
  enforced in the code but not yet in the cloud. Per-component secret scopes
  are a gate for production cells, not for previews.

### 7. Residency of platform data

A project's residency covers the project's data: what its cell stores.
Platform data is the platform's, and it is stored where the control plane
is, whatever the residency of the projects it concerns. That includes the platform accounts' emails and profiles, the
email addresses invitations are sent to, and each registry entry's project
name and origins.

Decided on 2026-12-09: the platform makes no residency promise for its own
data. Residency covers the end-user data inside projects, which is what a
project's cell stores. What cells may read of the platform stays narrow
(ADR 098). Where customers read about residency, it should say that it
covers end-user data in projects and not the platform's data.

The control plane stays in Frankfurt. Since cells no longer read a copy
(ADR 098), its database needs a copy only to recover from: no cell region
holds one. That recovery copy should sit in a second EU region (Paris, or
another region close to both Vercel and Aurora); until it does, a failover
of the control plane leaves the EU.

### 8. One server stays the simple case

Everything above degrades to one process and one database: the registry's
entries are local, a create is one transaction, there is no copy, no hop
and no second key. The test suite's run without any
cell configuration is the one that gates a release. Cells are an add-on to
that shape, never a fork of it.

## Consequences

- A cell holds no platform row, so a cell cannot be used to sign in to the
  platform or to read the platform's accounts.
- The control plane is the single writer of who may act on a project, and
  the only one who answers it. A cell that cannot reach it serves the
  answers it keeps for up to 30 s, then answers platform accounts 503 (ADR
  098).
- A project's events in a cell are not, by themselves, a complete record of
  who could administer the project. Until the open question below is
  settled, that record is the platform's events.
- Platform data, EU customers' administrative data included, stays with
  the control plane and its recovery copy. Residency still promises nothing
  for it.
- Until secrets are scoped per component in the hosted cloud, a compromise
  of one region's function exposes every region's secrets.

## Open questions

- **Audit of platform access in the project's cell.** Recommended: the
  control plane writes the event in its own database and also into the
  project's cell, so the project's event list is complete. Not built.
- **Caching of sessions, tokens and authorization.** Deferred on
  2026-12-09 and kept as a proposal: the edge cache policy a project already
  has (none, jurisdiction, global) extended to object kinds, only positive
  answers cached, revocation by expiry, invalidation and an epoch. One
  independent Valkey per region comes with it.
- **When per-component secret scopes are enforced.** Recommended: as a gate
  for production cells.

## Alternatives considered

- **The platform as a non-project.** Rejected: it needs a second identity
  engine and breaks the single-server case (§1).
- **Platform access in the project's cell.** Writes would land where ADR
  053 §2 expects, but listing an account's projects would need every cell,
  and a cell would need a write path to platform data. Rejected for now.
- **A stub `projects` row in the control plane for each cell project.**
  The first build. Rejected: it duplicated keys, name and origins, and a
  create could leave a project only one side knew (D94).
