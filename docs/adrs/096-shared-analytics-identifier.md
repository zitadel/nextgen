# ADR 096: A Hashed User Id as the Shared Analytics Identifier

> **Status:** Proposed
> **Date:** 2026-12-03

## Context

The CLI sends its product analytics under a random install id that is never linked to a person. The console sends its analytics under its own identifiers. A developer's journey across the CLI and the console cannot be followed, because the two never share an identifier.

[`docs/product-analytics.md`](../product-analytics.md) requires an explicit decision, consent, and an update to the CLI's telemetry rules and user notice before CLI activity may be linked to a developer. This ADR records that decision.

## Decision

1. A CLI run that holds a sign-in for its server sends the SHA-256 of the signed-in user's id as the `user_hash` dimension of its outcome events. The console sends the same value for the same user. Nothing else about the person is sent, and never the id itself.
2. Mixpanel receives the install id as `$device_id` on every event, and the hashed user id as `$user_id` on events from a run that holds a sign-in, so Mixpanel's simplified ID merge joins them to one person. No alias or identify call is sent. The sign-in is governed by the telemetry opt-out, which already decides whether any event is sent.
3. `distinct_id` stays the install id. With Mixpanel's simplified ID merge, an event that carries both `$device_id` and `$user_id` joins the install to the user. Events from before sign-in stay under the install id, and this change does not join them to the user.
4. The telemetry rules in `apps/cli/AGENTS.md` and the event catalog in `docs/product-analytics-events.yaml` name `user_hash` as the exception to the rule against identifying values.

## Consequences

- Events from one person's CLI runs and console sessions after sign-in can be joined on `user_hash`.
- A person who signs out or uses no session sends events without `user_hash`.
- The hash is not keyed, so anyone who knows a user id can compute its hash and find that user's events. Team admins can see member ids, so this path is real. Whether this residual risk is acceptable, or a keyed scheme is needed, is an open decision.
- The console side needs its own change, in the hosted add-on, before the join works end to end.
