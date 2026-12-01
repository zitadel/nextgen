---
title: Follow one sign-in through its events
summary: Events carry a correlation ID that joins the requests of one sign-in, invitation or project claim, and the console's Events screen, GET /events and zitadel event list filter by it.
date: 2026-11-28T03:46Z
cloud: true
pulls: [3371, 3435]
---

A sign-in, an invitation or a project claim takes several requests, often from different callers. Each event now carries a `correlation_id` that joins them, so you can read the whole story of one sign-in from its authorization request to its token. A correlation ID starts with `corr_`, so you can tell it from a request ID at a glance.

- The console's Events screen has a **Chain** filter. An event's row menu (**Only this chain**) and its drawer (**Same chain**) lead to the event's chain, and the drawer shows its **Correlation ID**. The search takes `chain:<id>` or a pasted `corr_…`, and the CSV export has a `correlation_id` column.
- `GET /events?correlation_id=…`, and from CLI 0.10.0 `zitadel event list --filter correlation_id=…`, return the events of one chain.
- An invitation's `journey_id` is its correlation ID.
- The event of a traced request names its trace in `metadata.trace_id`.
- Events recorded before this change have no correlation ID, so the filter does not match them.
- A request ID taken from your proxy's header (`server.request_id_header`) is now `req_` followed by the proxy's ID, like one the server mints. Search your proxy's logs for the part after `req_`.

[List events](https://preview.zitadel.com/docs/reference/api/events/listEvents)
