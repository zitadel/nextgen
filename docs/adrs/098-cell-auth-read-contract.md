# ADR 098: The Cell Auth Read Contract

> **Status:** Proposed (§1 to §4 implemented)
> **Date:** 2026-12-08
> **Context:** What a cell reads of the control plane's database to check a
> platform account's credential and access, how that is enforced, how fresh
> the copy must be, and what happens after a failover.
> **Amends:** [ADR 037](037-token-lifecycle.md) §Opaque tokens, for platform
> session tokens (as decision D95 did).
> **Related:** [ADR 097](097-platform-and-projects-storage-and-trust.md),
> [ADR 029](029-cryptography-secrets-and-key-lifecycle.md), amendment of
> 2026-12-08, [ADR 053](053-cross-project-principals.md),
> [ADR 095](095-personal-access-tokens.md), decisions D94 and D95 in the
> [design decisions log](../design/decisions.md), runbooks
> [cloud](../runbooks/cloud.md) and
> [AWS databases](../runbooks/aws-databases.md).

## Context

In a deployment with cells (ADR 097), a platform account's request to a
customer project is answered by the project's cell. The cell has to know
who is asking and whether they may: it checks the credential and the
account's platform access on its region's read-only copy of the control
plane's database, so the request does not cross to the control plane's
region.

The first build read that copy with `pg_read_all_data` and held the
platform's master key: a platform session token was a JWE sealed with a
platform key, and a signing key's public half came from unsealing its
private half. Every cell could therefore read every platform account's
profile and secrets, and mint any platform credential.

## Decision

### 1. A cell reads a fixed list of tables

What a cell's own work reads of the control plane's database is one list,
`cell.ReadContract`
([`read_contract.go`](../../apps/api/internal/cell/read_contract.go)):

| Purpose                                                      | Tables                                                                                                   |
| ------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------- |
| Where a project lives, whether its entry is active           | `project_registry`                                                                                       |
| How far behind the copy is, the platform epoch               | `cell_platform_heartbeat`, `cell_platform_epoch`                                                         |
| A platform credential                                        | `tokens`, `signing_keys`, `sessions`, `user_agents`, `checks`, `refresh_grants`, `users`                 |
| A platform account's access to a project, and operators      | `authz_catalogs`, `authz_assignments`, `authz_expression_edges`, `authz_membership_edges`, `authz_relation_closure` |

Nothing else of the platform is a cell's business: user attributes,
password hashes, passkeys, the sealed halves of keys, invitations, events,
teams' profiles and the platform's configuration are not on the list. A
person's row is read without its attributes.

### 2. A database role enforces the list

The control plane's database has a role, `cell_auth`, without login. Every
migrate of the control plane grants it exactly the tables of the list and
takes every other table of the schema from it, where the role exists. An
operator creates the role once and makes each cell's login a member. A cell
takes the role on its connections to the control plane's databases when
`NEXTGEN_CELL_PLATFORM_ROLE=cell_auth` is set; a cell whose login may not
take it answers platform requests with 503.

The control plane's read side in a region (the control plane's own handlers
on the copy, which answer platform reads there) is not a cell's check and
keeps its own login.

### 3. Changing the contract

- A statement of a cell's checks that starts to read another table fails
  with a permission error. The storage test `TestCellReadContract` runs
  every statement of the checks as the role, so that failure shows in CI,
  not in a region.
- Adding a table is a change to the list in code and to this ADR's table,
  reviewed as a widening of what a cell may know.
- The list is not versioned. During a deploy the control plane's database
  migrates before the cells run the new code, so a cell may run one
  release behind the schema. A table or column on the list is therefore
  changed in two releases: add the new shape, then stop reading the old one
  and drop it.

The first proposal was a schema of views per cell (`cell_auth_v1`). Grants
on the tables give the same boundary with no second shape to keep in step;
views come back if a cell must see only some rows of a table.

### 4. A cell checks credentials without a key

- **Session tokens** of the platform are opaque,
  `zst_<project>.<token id>_<secret><checksum>`; the token's row keeps the
  secret's hash. A cell checks the row, so a revoked or ended session is
  refused on the next request. A JWE session token is refused everywhere,
  with no fallback: everyone signs in once after the upgrade.
- **Personal access tokens** are checked by their row the same way
  (ADR 095).
- **Access tokens** are verified with the public half of the signing key,
  stored in the clear in `signing_keys.public_key`, then the session they
  stand in and the account's row are checked.
- A cell's platform side holds no master key, and a token sealed with a
  platform key is refused there unread.

### 5. How fresh the copy must be

| Condition                                                                 | What a cell does                                                                  |
| ------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| The copy is at most 5 s behind                                             | Checks on the copy                                                                |
| The copy is more than 5 s behind, or unreachable                           | Checks on the control plane's writer, with the same role                         |
| The writer is unreachable too, and the copy is more than 120 s behind      | A request a platform credential authenticates fails closed (503); customers' traffic goes on |
| The lag is unknown (no heartbeat, such as a preview's branch database)     | Not counted as lag                                                                |

The lag is read from a heartbeat row the database writes every second
(with `pg_cron`; otherwise the control plane writes it), measured on the
database's own clock. 120 s is the default of
`NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER`.

The 120 s also bounds two things a customer may ask about: how long a
revocation can take to reach a cell that is cut off from the writer, and
how long platform accounts keep working on projects from a copy while the
writer is down. Recommended: keep 120 s as a recorded bound, with an alert on it.
Open until confirmed.

A database that cannot be read gives 503, never 401 or 403, so an outage
does not sign anyone out of the console.

A refusal the copy gives is confirmed once on the writer, because the copy
may not have a new credential or grant yet: a confirmed refusal is kept 2 s,
and confirmations are limited to 20 per second per instance. Above that the
answer is 503. The review of 2026-12-08 recommends answering a refusal from
the copy without confirming it, with a short retry hint; open.

### 6. The epoch after an unplanned failover

An unplanned promotion of a copy may lose the last writes of the old
writer, a revocation among them. After one, an operator raises the
platform epoch (`cell_platform_epoch`, runbook
[AWS databases](../runbooks/aws-databases.md)). A cell refuses every
platform session token and personal access token created before it, so
platform accounts sign in again.

Open gaps: the control plane does not apply the epoch to its own requests,
access tokens are not covered, and role assignments made just before the
failover are not re-checked. The failover procedure should raise the epoch
itself rather than rely on an operator.

### 7. One server has none of this

A server without cells checks credentials and access on its own database.
There is no copy, no role and no epoch, and nothing here applies.

## Consequences

- A cell cannot read a platform account's profile, credentials' secrets or
  keys, and cannot mint a platform credential.
- In the hosted cloud this is a boundary only once each region's function
  holds only its own secrets (ADR 097 §6). Until then a function holds the
  login that could read more.
- Turning the role on is an infrastructure step per environment, described
  in the [cloud runbook](../runbooks/cloud.md#previews-with-cells-aws-aurora).
- Every table a cell's check starts to need is a reviewed change.
