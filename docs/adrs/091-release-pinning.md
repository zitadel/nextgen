# ADR 091: Release Pinning

> **Status:** Proposed
> **Date:** 2026-11-30
> **Context:** [#1635](https://github.com/zitadel/nextgen/issues/1635)
> **Amends:** [ADR 085](085-which-release-serves-a-request.md) §2
> **Related:** [ADR 035](035-configuration-environments.md),
> [ADR 066](066-operation-policies.md),
> [ADR 088](088-abuse-protection-per-operation.md)

## Context

An app's code and its sign-in configuration are deployed separately. Zitadel
serves each sign-in the newest release deployed to the app's origin. So the
two can fall out of step, a problem known as version skew: when the app is
rolled back on its host, or when a browser tab still runs an older build of
the app. For example, a new release adds a required field to the sign-up step,
and an older build of the app does not know how to show it.

Zitadel already protects a sign-in once it has started. When a flow starts,
its state (the encrypted flow cookie) and its authentication attempt record
the deployment and release that served it, and every later step runs on that
same deployment. What this does not cover is the start: each new sign-in gets
the newest release, whichever build of the app starts it.

Hosts solve the same problem for the app's own backend. Vercel's
[skew protection](https://vercel.com/docs/skew-protection) keeps an older
client talking to the deployment it was built with, by sending that
deployment's ID with each request.

A rollback, for example:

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
    Note over Zitadel: Without a pin: serves R2, which app v1 was not built for
    Note over Zitadel: With a pin to R1: serves R1, if R2's deploy kept R1 pinnable
```

A release is security configuration: its flows, factors, sign-up and
protection policies. Whoever signs in controls the request, so any release a
pin can reach is one they can choose, the weakest included. Which releases a
pin can reach is therefore decided by a deploy, never by the request.

## Decision

### A deploy decides what a pin can reach

- Each deployment stores a list of earlier deployments that stay pinnable on
  its targets, and its deploy event records the list.
- The release being deployed sets how many, in `.zitadel/pinning.json`, which
  is reviewed and deployed with the rest of the release:

  ```json
  { "keep": 2 }
  ```

  Without the file, `keep` is 0 and nothing earlier stays pinnable.
- The deploy builds the list from the previous deployment on the target and
  that deployment's own list, newest first, up to `keep`. It never reaches
  further back. So a deployment with `keep: 0` is a permanent cut: nothing
  before it can be pinned again, whatever later releases set.
- A rollback is a new deploy of the older release, and builds its list the
  same way.

| Deploy | Release | `keep` | List |
| --- | --- | --- | --- |
| `dep_1` | `rel_1` | 0 | none |
| `dep_2` | `rel_2` | 2 | `dep_1` |
| `dep_3` | `rel_3`, adds MFA | 0 | none |
| `dep_4` | `rel_4` | 2 | `dep_3` |

`dep_4` cannot reach `dep_1` or `dep_2`: `rel_3` cut them.

### A request picks from that list

- The build sends the release ID in the `X-Zitadel-Release` header when it
  starts a sign-in (`createFlow`).
- The server finds the target and its newest deployment from `Origin`, as
  ADR 085 says.
- It serves the pinned release if it is that deployment's release or one on its
  list. Otherwise it serves the newest deployment, as without a pin.
- The response's `X-Zitadel-Release` header names the release that served, so
  the app can see when its pin was not honoured.
- The rest of the sign-in stays on that release: the flow state records it.
- `setUserPassword` takes no pin.

```http
POST /flows HTTP/1.1
Origin: https://app.example.com
X-Zitadel-Release: rel_01KB3F7Y4Q2M8XVN

{ "project_id": "proj_01K9AA9M3K7E2QX8VB4T", "purpose": "login" }
```

```http
HTTP/1.1 201 Created
X-Zitadel-Release: rel_01KB3F7Y4Q2M8XVN
```

### Amends ADR 085 §2

ADR 085 says an older deployment that named an origin never answers. With this
ADR, it answers a pin while it is on the list of the deployment the origin
serves.

## Security

- The header is not a secret, and `Origin` is not a boundary against whoever
  sends it. What a forged pin can reach is the newest deployment's list on any
  origin the project admits.
- That list is empty unless a release sets `keep`, so a project that never
  pins exposes nothing.
- A release that tightens security sets `keep: 0` in the same change, and the
  older releases are unreachable as soon as it is deployed.
- A pin can never make a sign-in weaker than the list allows: one outside it
  gets the newest release.
- Revoking a release keeps its meaning, never serve or deploy it again. It is
  not needed to close a downgrade.

## Rejected alternatives

- **Every deployment ever made to the origin.** A forged pin reaches every
  older, weaker release until someone revokes it, and revoking also removes
  the rollback target.
- **The last N deployments from the full history.** A later deploy with a
  larger N would bring back releases a `keep: 0` cut.
- **A time window, as Vercel's maximum age.** A pin stops working at an
  arbitrary moment, with no deploy and no event. After a release that tightens
  security, older ones stay reachable until the window ends.
- **A deploy flag for `keep`.** It would depend on what CI or the console
  passes, not on the reviewed release.
- **Refusing a pin outside the list with `409`.** After a host rollback the app
  reloads into the same build and the same pin, and loops. The newest release
  is the current configuration, so serving it weakens nothing.

## Future possibilities

- **A/B testing.** A staged deploy adds a release to the list without serving
  it, and the app pins it for some visitors. Events record the release that
  served each sign-in.
- **Pinning by content.** A digest of the release's content, instead of its
  ID, would let the same build work across projects.
