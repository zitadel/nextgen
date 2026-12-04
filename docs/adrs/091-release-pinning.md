# ADR 091: Requested Releases

> **Status:** Proposed
> **Date:** 2026-11-30
> **Context:** [#1635](https://github.com/zitadel/nextgen/issues/1635)
> **Amends:** [ADR 085](085-which-release-serves-a-request.md) §2
> **Related:** [ADR 035](035-configuration-environments.md),
> [ADR 066](066-operation-policies.md),
> [ADR 088](088-abuse-protection-per-operation.md)

## Context

### Terms

- A **release** is a saved, unchangeable copy of a project's sign-in setup:
  the files in `.zitadel/`, such as flows, factors, sign-up and protection
  policies.
- A **deployment** puts a release live on a **target**: the project's primary
  origins, or a preview URL.
- When a browser starts a sign-in (`POST /flows`), Zitadel uses the request's
  `Origin` to find the target, and serves the newest deployment there
  (ADR 085).

### The problem

The app's code and its sign-in setup are deployed separately: the app by its
host, the setup by Zitadel. So the app can run against a release it was not
built for:

- the host rolls the app back to an older build;
- a browser tab still runs an older build.

For example, a new release adds a required field to sign-up, and the older
build of the app does not know how to show it.

A sign-in that has already started is safe. Its state (the encrypted flow
cookie and the authentication attempt) records the deployment it started on,
and every later step uses that deployment. Only the start is exposed: a new
sign-in always gets the newest release.

Hosts have the same problem with the app's own backend. Vercel's
[skew protection](https://vercel.com/docs/skew-protection) solves it by having
the app send the ID of the deployment it was built with.

```mermaid
sequenceDiagram
    participant Host as App host
    participant Browser
    participant Zitadel
    Note over Host,Zitadel: App v1 is built against release R1. Both are deployed.
    Host->>Host: Deploy app v2, built against R2
    Zitadel->>Zitadel: Deploy R2 to the app's origin
    Host->>Host: Roll back to app v1
    Browser->>Zitadel: Start a sign-in from app v1
    Note over Zitadel: Without a requested release: serves R2, which app v1 was not built for
    Note over Zitadel: Requesting R1: serves R1, if R2's deploy retained R1
```

### The risk

A release decides how secure a sign-in is. An older release may have no MFA
step, open sign-up, or looser rate limits. The person signing in controls the
request, so if they can pick a release, they will pick the weakest one they can
reach. Which releases a request can reach must therefore be decided by a
deploy, never by the request.

## Decision

The app can ask for the release it was built against. Zitadel serves it only if
the current deployment allows it.

### 1. The app requests a release

The app sends the release ID in the `X-Zitadel-Release` header when it starts a
sign-in. That header names the requested release.

```http
POST /flows HTTP/1.1
Origin: https://app.example.com
X-Zitadel-Release: rel_01KB3F7Y4Q2M8XVN

{ "project_id": "proj_01K9AA9M3K7E2QX8VB4T", "purpose": "login" }
```

Only starting a sign-in takes a requested release. `setUserPassword` does not start a
sign-in: it keeps following `Origin` (ADR 085), so an older release's password
rules never apply to a password change.

### 2. Each deployment lists the deployments it retains

- Only the project's primary origins retain earlier deployments. On each
  primary origin, a deployment keeps its **retained deployments**: the earlier
  deployments there whose release a sign-in may still request. Each primary
  origin gets its own list. The deploy event records it.
- A preview URL retains none: it always serves its newest deployment. A
  preview URL is usually new and has no history worth returning to.
- The release decides how long the list is, in its **release retention**
  settings, `.zitadel/releases/retention.json`,
  a single settings file like `.zitadel/oauth/oauth.json`. It is reviewed and
  deployed with the rest of the release:

  ```json
  { "keep": 2 }
  ```

  Without the file, `keep` is 0 and the list is empty. `zitadel settings
  release-retention` writes it.
- A new list is taken only from the previous deployment and its own retained
  deployments, newest first, up to `keep`. It never reaches further back.
- So `keep: 0` is a permanent cut on that primary origin: no deployment before
  it can be requested there again, even if a later release sets a higher `keep`. An older release comes
  back only through a new deploy of it, which serves it to everyone.
- A rollback is a new deploy of the older release, and gets its list the same
  way.

Four deploys to one primary origin:

| Deploy | Release | `keep` | Retained deployments |
| --- | --- | --- | --- |
| `dep_1` | `rel_1` | 0 | empty |
| `dep_2` | `rel_2` | 2 | `dep_1` (the only earlier one) |
| `dep_3` | `rel_3`, adds MFA | 0 | empty |
| `dep_4` | `rel_4` | 2 | `dep_3` |

`dep_1` and `dep_2` can never be requested again: `rel_3` cut them. To use
`rel_1` again, someone has to deploy it.

### 3. Zitadel serves the requested release, or the newest release

- Zitadel finds the target and its newest deployment from `Origin`, as today.
  On a preview URL that deployment serves, whatever release was requested.
- If the requested release is the newest deployment's release, or the release
  of one of its retained deployments, Zitadel serves it.
- Otherwise it serves the newest deployment, as if no release was requested.
- The rest of the sign-in stays on the release that served it.

Either way, the response says which release served:

```http
HTTP/1.1 201 Created
X-Zitadel-Release: rel_01KB3F7Y4Q2M8XVN
```

When a requested release is not served, Zitadel also records a
`flow.requested_release_not_served` event with the release that was requested
and the one that served. The app can see
the mismatch in the response header; the project can see and count it in its
events.

### 4. Change to ADR 085

ADR 085 §2 says an older deployment never answers. With this ADR, an older
deployment answers a request for its release while it is one of the newest
deployment's retained deployments.

## Security

- The requested release is not a secret, and `Origin` does not stop an
  attacker, who can set both. An attacker can reach at most the retained
  deployments of the newest deployment on any origin the project allows.
- The list is empty unless a release sets `keep`. A project that never sets it
  is not exposed.
- A release that tightens security sets `keep: 0`. Once it is deployed to the
  primary origins, the older releases can no longer be requested there, unless
  someone deploys one of them again. A preview URL never serves an earlier
  release.
- A requested release outside the list gets the newest release, so it cannot
  weaken a sign-in.
- Revoking a release still means one thing: never serve or deploy it again.
  It is not needed to block a downgrade.

## Rejected alternatives

- Let a request reach every release ever deployed to the origin. Every older,
  weaker release stays reachable until someone revokes it, and revoking also
  removes it as a rollback target.
- Keep the last N deployments from the whole history. A later deploy with a
  higher N would bring back releases that `keep: 0` cut.
- Use a time window, like Vercel's maximum age. Requested releases stop being
  served at a random moment, with no deploy and no event. And after a release that tightens
  security, older ones stay reachable until the window ends.
- Set `keep` with a deploy flag. Its value would depend on what CI or the
  console passes, outside the reviewed release.
- Retain earlier deployments on preview URLs too. A preview URL is usually new
  and has no history worth returning to, and it would be one more place an
  older, weaker release stays reachable.
- Refuse a requested release outside the list with `409`. After a host
  rollback, the app reloads into the same build with the same requested
  release, and loops.

## Future possibilities

- A/B testing. A future "staged" deploy could add a deployment to the retained
  deployments without serving it, so the app can request it for some visitors. Events already
  record which release served each sign-in.
- Requesting by content. Requesting a hash of the release's content instead of
  its ID would let the same app build work across projects.
