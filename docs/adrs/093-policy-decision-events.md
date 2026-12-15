# ADR 093: Policy Decision Events

> **Status:** Proposed
> **Date:** 2026-12-01
> **Amends:** [ADR 048](048-wide-events-internal-audit-primitive.md) §3 (a
> seventh category), [ADR 066](066-operation-policies.md) (a decision is
> recorded)
> **Related:** [ADR 049](049-events-api-retention-export.md),
> [ADR 088](088-abuse-protection-per-operation.md)

## Context

An operation policy (ADR 066) is evaluated before its operation and decides
whether it may proceed. That decision leaves no record:

- A denial shows only as the `4xx` of a `request.api` event, without the
  policy, the revision or the rules that failed.
- An admitted operation writes its own event (`auth.factor.password.set`),
  which does not say which policy revision admitted it.
- The audit mode ADR 066 keeps for later (evaluate, record, do not block)
  needs the decision as a wide event before it can exist.

## Decision

### 1. Two events record an evaluation

When an operation evaluates its policy instance, the decision is recorded as a
wide event (ADR 048):

- `policy.evaluate.denied` when a rule failed;
- `policy.evaluate.allowed` when every rule held.

Example. A project's password policy sets `min_length: 12`, and a user tries
to change their password to one that is 9 characters long. The policy refuses
it, and this event is recorded:

```json
{
  "id": "evt_01KX…",
  "event_type": "policy.evaluate.denied",
  "category": "policy",
  "entity_type": "policy",
  "entity_id": "pol_01KX…",
  "request_id": "req_01KX…",
  "user_id": "user_01KX…",
  "payload": {
    "operation": "auth.factor.password.set",
    "revision_id": "polrev_01KX…",
    "violations": { "min_length": 12 }
  }
}
```

| Field of the example | What it holds |
|---|---|
| `id` | The event's own key, minted per event. Two evaluations are two events; nothing deduplicates them. |
| `entity_id` | The policy that decided. |
| `payload.revision_id` | The revision of it that decided. |
| `payload.violations` | Each failed rule with its setting. Absent on `policy.evaluate.allowed`, which is otherwise the same. |
| `request_id` | Joins the decision to the operation's own event and to the request. The other envelope fields (`actor_id`, `session_id`, `flow_id`, `correlation_id`) are filled as on any wide event. |
| `user_id` | The user concerned, only when that user exists. An id from the caller's session is taken as it is; an id the request supplied is looked up first. A sign-up names none: its user does not exist yet. |

The policy context of the evaluation is never recorded: its values are
derived from the secret.

### 2. The event is written when the gate decides, outside the transaction

An event records an evaluation, not an operation. The gate writes it on its
own and best-effort: a failed write loses the event and never changes the
caller's answer. The write is synchronous: the request waits for it, up to a
short timeout, after which the event is given up. Other wide events commit
with the mutation they describe; this one does not, because:

- A denial has no transaction: the refused operation mutates nothing.
- An allowed decision is written the same way, so that one place writes both
  outcomes and no operation has to write the decision handed to it.
- The operation's own event already commits with the mutation and proves it
  happened. The policy event only says what the policy decided.
- The decision is made before the transaction opens, and a failed event write
  must not fail an operation the policy admitted.

So an allowed event can exist for an operation that failed afterwards, and
either event can be missing.

### 3. A category of its own

The events are of category `policy`, a seventh value next to the six of
ADR 048. `auth`, `session`, `admin` and `entity` events commit with the
mutation they describe and are not lost, apart from a failure event written
after its transaction was rolled back
([ADR 048 §7](048-wide-events-internal-audit-primitive.md#failure-events-and-aborted-transactions)).
A `policy` event never commits with a mutation, and a reader of the stream
can tell by the category. `policy.created` and `policy.updated` commit with a
publish and stay `admin`.

### 4. The platform chooses which decisions are recorded

The server setting `events.policy.decisions`
(`NEXTGEN_EVENTS_POLICY_DECISIONS`) is set by a self-hosting operator for
their deployment and by Zitadel for the hosted cloud. It is not part of a
release, applies to every project and operation on the server, and is read at
startup.

| Value | Events written |
|---|---|
| `none` | none |
| `deny` (default) | `policy.evaluate.denied` |
| `all` | `policy.evaluate.denied` and `policy.evaluate.allowed` |

### 5. What an operation does

The engine stays stateless and writes nothing. The service layer has one gate
that resolves the instance, evaluates, and writes the event, so a new
operation adds no event type and no recording code. It only has to:

- evaluate through that gate, before its transaction opens;
- mark a check ahead of the operation's own, which records nothing: the
  operation evaluates again, and the check runs before the request has paid
  what the operation costs, such as a sign-up's proof of work;
- mark an evaluation a domain guard refuses anyway, which records a denial
  and no allowed decision;
- say whether the user id comes from the caller's session, from the request,
  or names a user the operation is about to create.

Nothing is recorded without an instance, for the `constraints` projection, or
for `POST /policies/evaluate`.

A domain guard is not a policy rule, and its refusal is never an event of its
own:

- A guard that refuses before the policy is evaluated, such as an empty
  password, leaves no event: there was no decision.
- A guard that refuses a request the policy also evaluates, such as the
  server's length cap, changes only what is recorded of that evaluation. A
  denial by the policy is recorded as usual; an allowed decision is not,
  because the operation was not admitted.

## Consequences

- A refusal by a policy can be found, with the revision and the rules, and
  joined to its request. Audit mode has the event it waited for; it also
  needs the flow step's length check, which refuses before the gate, to
  follow the mode.
- The stream of `policy` events can undercount, and under `all` it holds
  allowed decisions whose operation then failed. It is a decision log, not
  proof of what happened; the operation's own events are that.
- A recorded decision costs one more write, which its request waits for,
  and one more event to store and export: a refusal under `deny`, and under
  `all` every admitted operation too, before its transaction.
- In a flow, the step refuses a password outside the length bounds before
  the gate runs, so that refusal leaves no event.

## Rejected alternatives

- The allowed event in the operation's transaction. It would mean "the
  operation committed under this revision" and never be lost, but the gate
  would hand every allowed decision to the operation that owns the
  transaction, each new operation would have to write it, and the operation's
  own event already proves the commit.
- No allowed event, and the revision id on the operation's own event.
  Nothing new to write on an allow, but every operation's payload changes,
  an operation without an event of its own records nothing, and audit mode
  still needs a decision event.
- A failure event per operation (`auth.factor.password.set.failed`). It
  matches `user.create.failed` and would cover domain guards, but adds an
  event type and a contract with every operation, and "every policy denial"
  becomes a filter over a growing list of types.
- Category `auth`. Its events commit with a mutation, all but the failure
  events of ADR 048 §7; these never do. Keeping them there would make every
  reader of `auth` check the event type to know which bar an event meets.
- A selection per operation on the template, or per project on the instance.
  The first has no operation that needs it yet. The second lets a project
  switch off the record of its own refusals.
- The engine writes the event. It has neither the project, the policy id nor
  storage, and ADR 066 keeps it stateless.

## References

Naming follows what operators already read elsewhere:

- [Google Cloud audit logs](https://cloud.google.com/logging/docs/audit):
  "Policy Denied" is one of four audit log types, next to Admin Activity,
  Data Access and System Event.
- [Azure Activity Log schema](https://learn.microsoft.com/en-us/azure/azure-monitor/platform/activity-log-schema):
  a `Policy` category holds the effects of Azure Policy, such as Audit and
  Deny.
- [Okta System Log event types](https://developer.okta.com/docs/reference/api/event-types/):
  `policy.evaluate_sign_on`, with the outcomes ALLOW, CHALLENGE and DENY.
- [OPA decision logs](https://www.openpolicyagent.org/docs/management-decision-logs):
  one record per decision with the policy revision, delivered best-effort.
  OPA records the input and masks it; here the context is never recorded.

## Amendment (2026-12-07): the payload has the policy name and the operation

A policy is named after what it configures, and more than one operation can
evaluate it
([ADR 066](066-operation-policies.md#amendment-2026-12-07-a-policy-is-named-after-what-it-configures)).
The payload of `policy.evaluate.denied` and `policy.evaluate.allowed`
therefore gets a `policy` field with the policy name. The `operation` field
stays and holds the operation in which the policy was evaluated, so the
events of one policy can be told apart by operation.

The denial in [§1](#1-two-events-record-an-evaluation) then has this payload.

```json
{
  "policy": "password",
  "operation": "auth.factor.password.set",
  "revision_id": "polrev_01KX…",
  "violations": { "min_length": 12 }
}
```

`violations` lists the failed rules among the rules that the operation
evaluates.
