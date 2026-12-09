# ADR 098: How a Cell Checks Platform Credentials

> **Status:** Proposed (§1 and §2 implemented)
> **Date:** 2026-12-08
> **Context:** How a cell checks a platform account's credential and access
> on the control plane's database, what it reads there, how fresh the copy
> must be, and what happens after a failover.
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

### 1. A cell checks credentials without a key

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

### 2. What a cell reads, and why it is not restricted

A cell's checks read the registry, the copy's heartbeat and epoch, the
rows of a credential check (tokens, the public halves of signing keys,
sessions with their user agents and factors, refresh grants, a person's
row without its attributes) and the authorization rows. They read them with
the cell's login on the copy, which may read the whole schema.

A narrower read was built and removed on 2026-12-09: a role, `cell_auth`,
granted only those tables, which a cell's checks took on their
connections. It was no boundary. In a region that is not the lead, the same
process answers the platform's own reads from the copy with the same login
(runbook: Platform reads in every region), and in the hosted cloud every
region's function holds every secret (ADR 097 §6). It only guarded against
a check reading a table it should not, at the cost of an operator step per
environment and 503s when the grants were missing.

A restricted read comes back when a cell's process holds only a cell's
secrets and logins: then a login of its own, granted only what its checks
read (or views of it), is a boundary.

### 3. How fresh the copy must be

| Condition                                                                 | What a cell does                                                                  |
| ------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| The copy is at most 5 s behind                                             | Checks on the copy                                                                |
| The copy is more than 5 s behind, or unreachable                           | Checks on the control plane's writer                                              |
| The writer is unreachable too, and the copy is more than 120 s behind      | A request a platform credential authenticates fails closed (503); customers' traffic goes on |
| The lag is unknown (no heartbeat, such as a preview's branch database)     | Not counted as lag                                                                |

An instance that has not probed the writer yet (a cold or thawed one)
counts it as reachable until its probe says otherwise.

The lag is read from a heartbeat row the database writes every second
(with `pg_cron`; otherwise the control plane writes it, and it takes over
a `pg_cron` beat that is 2 s old), measured on the database's own clock. 120 s is the default of
`NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER`.

The 120 s also bounds two things a customer may ask about: how long a
revocation can take to reach a cell that is cut off from the writer, and
how long platform accounts keep working on projects from a copy while the
writer is down. Recommended: keep 120 s as a recorded bound, with an alert on it.
Open until confirmed.

A database that cannot be read gives 503, never 401 or 403, so an outage
does not sign anyone out of the console. So does a hop a cell cannot verify
(a secret rotating, a hop expired on its way).

A refusal the copy gives is confirmed once on the writer, because the copy
may not have a new credential or grant yet: a confirmed refusal is kept 2 s,
and confirmations are limited to 20 per second per instance, and a
credential's to 2 per second (10 at once) per client address, so one caller
sending made-up credentials does not spend the others'. Above either the
answer is 503. An access token that fails on a signing key the copy has is
refused without a confirmation: only an unknown key, grant or session may
be newer than the copy. A check the copy cannot answer goes to the writer within the
same limit, and neither goes to a writer the last probe found down: 503. A
confirmation, and any check read on the writer while the copy is behind,
waits at most 800 ms for the writer, and a
cell's lookup of which cell holds a project at most 800 ms for both
databases together; one that fails is not tried again for 5 s, and the
placement read before is served meanwhile. A project this instance never
placed is served when the cell's own database holds it (asked within
another 800 ms), else answered 503. A customer's end user never
waits on the control plane's databases for longer. The review of 2026-12-08 recommends answering a refusal from
the copy without confirming it, with a short retry hint; open.

### 4. The epoch after an unplanned failover

An unplanned promotion of a copy may lose the last writes of the old
writer, a revocation among them. After one, an operator raises the
platform epoch (`cell_platform_epoch`, runbook
[AWS databases](../runbooks/aws-databases.md)). A cell, the control plane
and the control plane's read side in each region refuse every platform
session token and personal access token created before it, so platform
accounts sign in again, and no new credential is minted for an older one.
A cell keeps the highest epoch it has read on the copy or the writer; one
that has read none yet reads it on the writer, and answers a platform
credential 503 while neither can be read.

Open gaps: access tokens are not covered, so a refresh grant from before the
epoch keeps getting new ones until it ends, and role assignments made just
before the failover are not re-checked. The failover procedure should raise
the epoch itself rather than rely on an operator.

### 5. One server has none of this

A server without cells checks credentials and access on its own database.
There is no copy and no epoch, and nothing here applies.

## Consequences

- A cell's checks unseal nothing and cannot mint a platform credential.
- A cell's login can still read every table of the control plane's copy,
  profiles and sealed keys included. That ends only with secrets and logins
  per region (ADR 097 §6).
- Table and column changes to what a cell's checks read need two releases,
  because a cell may run one release behind the control plane's schema.
