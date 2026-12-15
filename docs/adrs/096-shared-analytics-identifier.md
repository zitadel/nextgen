# ADR 096: A Hashed User Id as the Shared Analytics Identifier

> **Status:** Proposed
> **Date:** 2026-12-03

## Context

The CLI sends its product analytics under a random install id that is never linked to a person. The console sends its analytics under its own identifiers. A developer's journey across the CLI and the console cannot be followed, because the two never share an identifier.

[`docs/product-analytics.md`](../product-analytics.md) requires an explicit decision, consent, and an update to the CLI's telemetry rules and user notice before CLI activity may be linked to a developer. This ADR records that decision.

## Decision

1. A CLI run that holds a sign-in for its server sends the SHA-256 of the signed-in user's id as the `user_hash` dimension of its outcome events. The console sends the same value for the same user. Nothing else about the person is sent, and never the id itself.
2. Mixpanel receives the install id as `$device_id` on every event, and the hashed user id as `$user_id` on events from a run that holds a sign-in, so Mixpanel's simplified ID merge joins them to one person. No alias or identify call is sent. The sign-in is governed by the telemetry opt-out, which already decides whether any event is sent.
3. A signed-in event is keyed by the hash: `distinct_id` and `$user_id` are the hashed user id, and `$device_id` is the install id. Events from before sign-in stay keyed by the install id.
4. The install's profile is written under its device key, `$device:<install id>`, whether or not the run holds a sign-in, so it stays with the events that Mixpanel files under that key.
5. The telemetry rules in `apps/cli/AGENTS.md` and the event catalog in `docs/product-analytics-events.yaml` name `user_hash` as the exception to the rule against identifying values.

## Consequences

- Events from one person's CLI runs and console sessions after sign-in can be joined on `user_hash`.
- A person who signs out or uses no session sends events without `user_hash`. As we read Mixpanel's simplified ID merge, once one event carries both the install id and the hash, the install's other events may be attributed to that user too, before sign-in and after sign-out. This reading is not yet confirmed against a live project, so the telemetry page does not promise that signing out ends the link.
- The hash is not keyed, so anyone who knows a user id can compute its hash and find that user's events. Team admins can see member ids, so this path is real. Whether this residual risk is acceptable, or a keyed scheme is needed, is an open decision.
- The console side sends the same value from the core console, self-hosted included, as `user_hash` ([Console ADR 0008](../../apps/console/docs/adrs/0008-console-product-analytics.md)). The join works end to end once both are deployed.
