---
name: zitadel-who-allowed
description: >-
  Answer "who allowed this?" for something an agent did in a project: trace
  an event or a decision back to the delegation it ran under, the user who
  granted it and the sign-in or consent that created it, then revoke it so
  every token under it stops working. Read it before revokeDelegation.
---

# Trace who allowed an agent's action, and revoke it

Every token an agent gets to act for a user is issued under a delegation:
the user's consent to a client, or a token exchange by a client of the same
application. The delegation's ID travels into every event and decision made
with that token, so any of them leads back to who allowed it.

```mermaid
sequenceDiagram
  participant Agent as You
  participant Z as Zitadel
  Agent->>Z: getEvent(event_id)
  Z-->>Agent: authz.decision.allowed, delegation_id, grantor
  Agent->>Z: getDelegation(delegation_id)
  Z-->>Agent: type exchange, parent_id
  Agent->>Z: getDelegation(parent_id)
  Z-->>Agent: type consent, grantor, created at sign-in with Okta
  Agent->>Z: revokeDelegation(root id), after the person confirms
  Z-->>Agent: chain revoked, every token under it refused
```

You need the project's admin role and the `events.read`, `delegation.read`
and, to revoke, `delegation.delete` scopes.

## 1. Find the action

Start from what the person points at: an event ID, a decision, a time, a
user or a client.

- An event ID: `getEvent` with `event_id`.
- A decision the API asked for: `listEvents` with `category=authz` and
  `event_type` one of `authz.decision.allowed`, `authz.decision.denied` or
  `authz.decision.asked`, narrowed by `user_id`, `client_id` or
  `created_after` / `created_before`. The decision ID is the event's
  `entity_id` and its `correlation_id`.
- A token an agent got: `listEvents` with `event_type=auth.token.issued`
  and `client_id` (the agent) or `user_id` (the person), with the time
  bounds.

These are the events that carry a delegation: the decisions an API asked
for, the tokens issued under one, and `authz.delegation.created` and
`authz.delegation.revoked` themselves.

Name `fields` to keep pages small, for example
`["id", "event_type", "created_at", "user_id", "client_id", "delegation_id", "grantor", "correlation_id"]`.

From the event, read:

- `delegation_id`: the delegation the token was issued under.
- `grantor`: the user who allowed it.
- `user_id`: the user the agent acted for; `client_id`: the agent.
- `correlation_id`: the chain of work the event belongs to.

An event without `delegation_id` was not made under a delegation: the
caller acted as itself, with a person's own session, a project secret, or a
client's own `client_credentials` token. Say so, and name the caller from
`actor_id` and `client_id`. There is no delegation to revoke; a person's
sessions end with `revokeSession`.

## 2. Read the delegation and its chain

`getDelegation` with `delegation_id` and `project_id` answers:

- `type`: `consent` (the user consented to the client) or `exchange` (a
  client of the same application exchanged the user's token).
- `grantor`, `user_id`, `client_id`, `resource`, `scopes`, `created_at`,
  `expires_at`, and `active`.
- `parent_id`: for an exchange, the delegation of the token it exchanged.

In a host that speaks MCP Apps, such as Claude, `getDelegation` also shows
the person the whole trace as a view: the chain to the root, the decisions
under the delegation with their rules and context, and who approved them.
Its revoke buttons only put a request in the chat; you still ask before you
call `revokeDelegation`.

Follow `parent_id` with `getDelegation` until it is null. The last one is
the root: the consent the person gave, where the chain began.

To see how the root came about, `listEvents` with `entity_id` set to its ID
and `event_type=authz.delegation.created`, then `listEvents` with that
event's `correlation_id`, or its `request_id` when it has none: for a
consent, the sign-in that created it, from `auth.request.created` to
`auth.token.issued`. Only `request.api` events
carry the caller's IP address and user agent, in `metadata.client`.

To see everything else the same agent may do for the same user,
`listDelegations` with filters `user_id` and `client_id`, each with
`equals`, and `active` `equals` `true`.

## 3. Report

Tell the person, in plain words: who acted (the client), for whom (the
user), who allowed it (the grantor) and how (a consent at a time, or an
exchange of which parent), for which API (`resource`) and scopes, and
whether it is still active. Link each claim to the event or delegation ID
it comes from.

## 4. Revoke

Ask the person which link to cut, and confirm before you call:

- `revokeDelegation` on the delegation the action ran under ends it and
  every delegation exchanged from it, and leaves its parent alone.
- `revokeDelegation` on the root ends the whole chain: the consent goes,
  with the client's refresh tokens and unredeemed codes for that user, so the
  client has to ask the user again.

Pass `delegation_id` and `project_id`. An access token issued under any
revoked delegation is refused from its next call. Revoking one that is
already revoked changes nothing.

## 5. Verify

- `getDelegation` answers `active: false` for the one you revoked.
- `listEvents` with `entity_id` set to its ID and
  `event_type=authz.delegation.revoked` shows the event: `reason`
  `admin_revoked` and the count of `revoked_children`. Each delegation below
  it has its own event with `reason` `parent_revoked`.
- `listDelegations` with the same `user_id` and `client_id` and `active`
  `true` no longer lists it.

Delegations also end on their own. `authz.delegation.revoked` with `reason`
`config_undone` means `undoLoginConfig` withdrew the login config version
the delegation was created under; other reasons name the token or grant that
ended it.
