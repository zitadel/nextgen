# ADR 103: Project Webhooks

> **Status:** Proposed
> **Date:** 2026-11-11
> **Builds on:** [ADR 029](029-cryptography-secrets-and-key-lifecycle.md)
> (secret encryption), [ADR 047](047-dialect-id-generation.md) (ids),
> [ADR 048](048-wide-events-internal-audit-primitive.md) (events),
> [ADR 049](049-events-api-retention-export.md) (sinks, cursors, the shipper),
> [ADR 061](061-egress-policy-user-injectable-urls.md) (egress) and
> [ADR 064](064-cli-resource-commands.md) (CLI resources).
> **Amends if accepted:**
> [ADR 049 §3](049-events-api-retention-export.md#3-external-export-per-sink-delivery)
> (a project's webhooks are a resource of their own, not project-scoped sinks)
> and [ADR 047 §2](047-dialect-id-generation.md) (registers the `hook`
> prefix).
> **Related:** ADR 104, proposed apart from this one (versions of event
> payloads).

## Context

A project's events reach the outside in two ways today: `GET /events`, and the
shipper, which POSTs every event to the sinks named in the server's
configuration ([ADR 049](049-events-api-retention-export.md)). Those sinks are
the operator's. A customer cannot point their own endpoint at their project's
events, choose which events it gets, or check that a request came from Zitadel.

Much of what that needs exists:

- the shipper delivers events in order from a cursor, at least once, and
  lists only settled events;
- the spec documents one webhook per event type, whose body is the event as
  `GET /events` returns it;
- `webhook.read`, `webhook.write` and `webhook.delete` are reserved scopes,
  and the resource map sketches the resource.

**In scope:** a webhook resource a project's administrators manage; a filter
by event type; a signature on every delivery and the secret behind it;
delivery to customer-chosen URLs; a test delivery; API, console and CLI.

**Not in scope:** a log of every delivery attempt; retrying each event on its
own schedule; filters other than the event type; team-scoped webhooks;
versions of the payload (§6).

## Decision

### 1. The webhook resource

A webhook is a row of its own table, `webhooks`, owned by one project. Its
delivery cursor is two columns on that row. It is a runtime resource: no
release pins it, so a deploy or a rollback never changes where events go.

The operator's sinks stay as ADR 049 has them, in `event_sinks` with their
cursors per project. ADR 049 sketched a project's webhook as one more row
there. A webhook belongs to one project, so it needs no cursor table, and
`event_sinks` identifies a sink by its URL, which two webhooks may share.

```jsonc
{
  "id": "hook_01KWH3B7K2M9P4R6T8V0X2Z4C6",
  "project_id": "proj_01JD2Q6V3R8M5K7N9P1T4W6Y8A",
  "url": "https://api.acme.com/hooks/zitadel",
  "description": "User sync",
  "event_types": ["user.created", "user.updated", "user.deleted"],
  "enabled": true,
  "status": "healthy",
  "disabled_reason": null,
  "last_delivered_at": "2026-11-11T10:00:12Z",
  "last_error_at": null,
  "last_error_status": null,             // the HTTP status; null with no response
  "last_error_reason": null,             // why there was no response (§10)
  "failing_since": null,
  "next_attempt_at": null,
  "previous_secret_expires_at": null,
  "created_at": "2026-11-11T10:00:00Z",
  // Only in the responses to create and rotate_secret:
  "secret": "whsec_…"
}
```

- **`id`** carries the `hook` prefix, minted when the row is inserted
  ([ADR 047](047-dialect-id-generation.md)). The operator's sinks keep `sink`:
  they are named in the server's configuration and are not an API resource.
  No `sink_` id is in the spec yet, so nothing public changes. Error codes are
  `webhook.*`, as an application's are `application.*` beside its `app`
  prefix.
- **`url`** is `https`, at most 2048 characters, with no userinfo. A caller
  that may not change the webhook reads only its scheme and host (§7).
- **`event_types`** holds event types as `GET /events` names them, each
  once, or the single entry `*`. It is never empty.
  - `*` is every type the server writes, those added later included, except
    `request.api`. That type is every API call, and a receiver that calls the
    API for each event it gets would feed itself. It is delivered only when
    named.
  - The list is checked against the types the server writes, on write only.
    A stored type the
    running server does not know matches nothing and is not an error, so a
    retired type and a rolled-back server both keep the webhook working.
- **`status`** says how delivery is going, so that no reader compares
  timestamps. Whether the webhook is on is `enabled`, not `status`: a webhook
  that is `failing` is still enabled, and the server keeps trying it (§4).
  `status` is worked out when read and never stored, so it cannot disagree
  with the fields it is read from. The first that applies:
  - `disabled`: `enabled` is false. `disabled_reason` says who did it.
  - `unclaimed`: the project is not claimed, so nothing is sent (§4).
  - `failing`: the webhook is enabled and its last attempt failed.
    `failing_since` is the first failure since the last success,
    `next_attempt_at` when the server tries again.
  - `healthy`: none of these. The webhook is enabled and its last attempt, if
    there was one, succeeded.
- **`disabled_reason`** is stored, and `null` while the webhook is enabled:
  `user` (someone set `enabled` to false), `failing` or `gone` (the server
  gave up, §4).
- A project holds at most 10 webhooks. Two projects, or two webhooks of one
  project, may name the same URL.
- Deleting a project deletes its webhooks.

### 2. What an endpoint receives

```http
POST /hooks/zitadel
Content-Type: application/json
webhook-id: evt_01HZY…
webhook-timestamp: 1794391200
webhook-signature: v1,K5oZfzN95Z9UVu1EsfQmfVNQhnkZ2pj9o9NDN/H/pI4=

{
  "id": "evt_01HZY…",
  "type": "user.created",
  "created_at": "2026-11-11T10:00:00Z",
  "project_id": "proj_abc",
  "actor":  { "type": "human", "id": "user_xyz" },
  "entity": { "type": "user",  "id": "user_123" },
  "data": { "schema_id": "sch_…", "attribute_keys": ["email", "name"] }
}
```

- The body is one envelope for every event type, every field always
  present: the event's `id`, its `type`, `created_at` and `project_id`, who
  caused it (`actor`) and what it is about (`entity`), each `null` when the
  event has none, and `data`. An event that names only a type or only an id
  keeps the object, with the other half `null`.
- `data` is the event's payload as stored, already redacted
  ([ADR 048](048-wide-events-internal-audit-primitive.md)), `{}` when empty.
  It is not the resource. A receiver that needs more reads the resource by
  `entity.id`, or the whole event with `GET /events/{event_id}`.
- The spec describes the envelope once and types `data` per event type from
  the payload schemas `GET /events` uses.
- The operator's sinks are not this: they keep receiving the event as
  `GET /events` returns it, unsigned (ADR 049).
- The headers and the signature follow
  [Standard Webhooks](https://www.standardwebhooks.com/): HMAC-SHA256 over
  `{webhook-id}.{webhook-timestamp}.{body}`, base64, with the bytes sent as
  the body.
- `webhook-id` is the event's id. It is the same on every retry, so a
  receiver drops duplicates by it.
- `webhook-timestamp` is the time of the attempt, not of the event, so a
  retry hours later still passes a receiver's five-minute tolerance.
- Any `2xx` acknowledges. The response body is ignored.

### 3. The secret

- The server generates it: 32 random bytes, shown as `whsec_` and their
  base64. A caller cannot choose it.
- It is returned in the response to create and to `rotate_secret`. No other
  response, event or log carries it.
- Create and `rotate_secret` take an `Idempotency-Key`, as creating an
  application does. The server keeps the key's hash for 24 hours:
  - the same key with the same body answers as the first request did, with
    the same webhook and the same secret, and writes nothing;
  - the same key with another body is `webhook.idempotency_key_reused`.

  So a caller whose request timed out repeats it and gets the secret it
  missed. That repeat is the one other way to read a secret. Without a key a
  repeated create makes a second webhook and a repeated rotation rotates
  again.
- It is stored encrypted with the project's secret encryption key
  ([ADR 029](029-cryptography-secrets-and-key-lifecycle.md)), through the
  `KeyService` the variable service encrypts a secret variable with. It is not a variable: a variable is frozen per deployment and
  split by target kind ([ADR 069](069-variables-per-kind-frozen-per-deployment.md)),
  and one name holds one value.
- `rotate_secret` issues a new secret and keeps the previous one valid for 24
  hours. During that time every delivery carries two signatures, one per
  secret. A second rotation inside the window drops the older of the two.
- A webhook whose secret cannot be decrypted fails its deliveries. Nothing is
  ever sent unsigned.

### 4. Delivery

![An API request writes an event to the events table; a wake-up starts the delivery engine, which reads the webhooks table and sends signed events to the endpoint; a failed delivery asks for a delayed wake-up.](../assets/adr-103-webhook-system.svg)

The shipper delivers, with the cursor and the settled-events bound of
ADR 049. The events table and each webhook's cursor decide what is sent. A
wake-up only says that a project has something new:

- A server that runs until it is stopped wakes its own shipper when a
  request has written an event, and checks on a timer besides.
- A server that runs only while it serves a request, as the hosted cloud's
  does, calls a wake hook the operator configures. On the hosted cloud that
  hook is a function beside the server
  ([ADR 084](084-hosted-cloud-business-systems.md)): it publishes a message
  to a queue, whose consumer calls the server's delivery path for the
  project. A retry is a delayed message. The server itself knows no queue.
- A lost wake-up loses no event: the next one in the project delivers
  everything after the cursor. The hosted cloud also has a scheduler call
  the delivery path once an hour, so a quiet project does not wait for its
  next event.

What changes for a project's webhook:

- **Start.** The cursor is set when the webhook is created, so a new webhook
  gets no history. Changing `url` keeps the cursor and makes the webhook due
  at once, so a corrected address is not held to the old one's wait.
- **Filter.** An event whose type the webhook does not list is skipped, and
  the cursor moves past it.
- **Order.** Events arrive in `(created_at, id)` order. A failed delivery
  holds back the events after it, for that webhook only.
- **Moving past an event.** `POST /webhooks/{webhook_id}/skip` names the
  event the webhook is held at (`blocked_event_id`, below). The cursor moves
  past that one event, a `webhook.event_skipped` event records which, and
  the webhook is due at once. Any other event id is `webhook.conflict`, so a
  repeated request skips nothing more.
- **Retry.** After a failure the next attempt waits, from 5 seconds doubling
  to at most 1 hour. An endpoint that answers `429` or `503` with a
  `Retry-After` header is not tried again before the time it names, up to the
  same hour. A success resets it.
- **Giving up.** A webhook is disabled, and a `webhook.disabled` event
  written, when it answers `410` (`disabled_reason: gone`), or when it has
  failed for 3 days and at least 20 attempts without a success
  (`disabled_reason: failing`).
  - Only what the endpoint did counts: an answer that is not a `2xx`, or a
    connection to it that failed. A fault of the server's own
    (`last_error_reason: internal`, §10) is retried and never counted, so a
    key the server cannot read disables nobody's webhook.
  - The attempts are counted beside the days because the days alone are the
    time since the first failure: a webhook that failed once and was then
    not tried for three days would be disabled by its next failure.
- **Enabling** a disabled webhook takes `resume_from` beside `enabled: true`:
  - `now`, the default, sets the cursor to now. What happened while the
    webhook was disabled is not sent.
  - `backlog` keeps the cursor, so the webhook gets everything retention
    still holds.

  The response carries `skipped_events`, how many events the webhook's
  `event_types` match that it will not get, counted up to 10 000. A failing
  webhook keeps its backlog for as long as retention holds the events.
- **Before the claim** a project's webhook delivers nothing (ADR 049 §4),
  and its `status` is `unclaimed`.
- **Egress.** The URL is the customer's, so every request goes through the
  hardened client of [ADR 061](061-egress-policy-user-injectable-urls.md). A
  redirect is a failure, not followed. Each request has a 10 second deadline.
  §10 has what an operator may open beside it.
- **One sender.** A server takes a time-limited lease on a webhook before it
  ships it, so replicas do not each deliver every event.
- **Isolation.** Webhooks ship concurrently, each within its own time budget,
  so a slow endpoint delays only itself.

Whether a webhook keeps up is read from what it still owes, as a consumer's
lag is:

- `GET /webhooks/{webhook_id}` returns `oldest_pending_event_at`, the
  `created_at` of the oldest event the webhook still owes, `null` when it
  owes none, and `pending_events`, how many it owes, counted up to 10 000.
- It also returns `blocked_event_id`, the id of that oldest event while the
  webhook's `status` is `failing`, and `null` otherwise.
  `GET /events/{event_id}` then shows what the endpoint refuses.
- All three count only events the webhook's `event_types` match. They are
  worked out when read and never stored. The list leaves them out, so it
  does not scan every webhook's backlog.
- Lag is now minus `oldest_pending_event_at`, not now minus the cursor: in a
  quiet project the cursor ages while nothing is owed.
- The count has a limit because the cursor is a position in time, not a
  numbered offset, so counting reads the backlog.

The server records these metrics:

| Metric | Kind | Answers |
|---|---|---|
| `zitadel.webhook.deliveries` | counter, by outcome | how many are sent, and how they end |
| `zitadel.webhook.delivery.duration` | histogram | how long an endpoint takes |
| `zitadel.webhook.event.delay` | histogram | how old an event is when it arrives |
| `zitadel.webhook.pending_events` | histogram | how large a webhook's backlog is after a run |
| `zitadel.webhook.oldest_pending.age` | histogram | a webhook's lag in time after a run |

- The last two are observed once per webhook at the end of its delivery
  run, by the server that holds its lease. They are histograms of those
  observations, not gauges: without the webhook's id a gauge is one series
  that every webhook overwrites, and the hosted cloud has no process that
  could sample one.
- No metric is labelled with a webhook's id where the number of projects has
  no bound, as on the hosted cloud. One webhook's lag is read from the API.

### 5. Events

`webhook.created`, `webhook.updated`, `webhook.deleted`,
`webhook.secret_rotated`, `webhook.disabled` and `webhook.event_skipped`
join the [catalog](../design/api/events-catalog.md), and a webhook can
subscribe to them. Their payloads hold `url` as its scheme and host only,
`description`, `event_types` and `enabled`, and never the secret.
`webhook.disabled` also holds `disabled_reason`, and `webhook.event_skipped`
the skipped event's id. For many receivers the
path is the credential, as the query can be, and an event is kept, read
through `GET /events` and sent on to sinks and to other webhooks.

### 6. Versions

A webhook carries no version. Versions of event payloads are proposed apart
from this ADR, as ADR 104. If they are accepted, a webhook gains a pinned
version then, and every webhook that exists takes the first one: with one
shape in existence there is nothing to guess.

Until then the rule for a payload is the catalog's: fields and event types
may be added, and a receiver ignores what it does not know.

### 7. API

| Operation | Request | Permission |
|---|---|---|
| List | `GET /webhooks` | `webhook.read` |
| Get | `GET /webhooks/{webhook_id}` | `webhook.read` |
| Create | `POST /webhooks` | `webhook.write` |
| Update | `PATCH /webhooks/{webhook_id}` | `webhook.write` |
| Delete | `DELETE /webhooks/{webhook_id}` | `webhook.delete` |
| Rotate the secret | `POST /webhooks/{webhook_id}/rotate_secret` | `webhook.write` |
| Send a test | `POST /webhooks/{webhook_id}/test` | `webhook.write` |
| Skip an event | `POST /webhooks/{webhook_id}/skip` | `webhook.write` |

- Every path is under `/api/v1/projects/{project_id}`, here and in the rest
  of this ADR, and neither a body nor a query names the project
  ([ADR 101](101-project-in-the-path-and-the-platform-tree.md) §1).
- The operations are `x-zitadel-availability: both`, as `listEvents` is: the
  platform project has events of its own, so its webhooks are served under
  `/platform/webhooks` (ADR 101 §2).
- Every operation takes an API credential with the scope, or the console's
  session cookie.
- Create takes `url`, `event_types` and optionally `description`. `PATCH`
  takes those and `enabled`, and at least one of them.
- Get also returns the webhook's lag (§4). List does not.
- Delete removes the row. There is no deleted state.
- **A test** sends one signed envelope of the type `webhook.test`, about
  the webhook itself, through the client every delivery uses, and waits for
  the answer.
  - The response is `200` whatever the endpoint did, with `status` (the
    HTTP status, `null` with no response), `reason` (§10's list) and
    `duration_ms`.
  - It is not an event: it is not stored, moves no cursor, changes no
    `last_*` field and never counts towards giving up. A disabled webhook
    can be tested.
- The three permissions are the reserved scopes, added to the system catalog.
  A team-scoped credential holds none of them.
- **Roles.** A session needs the project's viewer role for `webhook.read`
  and its admin role for `webhook.write` and `webhook.delete`. A webhook is
  a standing export of the project's events to an address outside it, and it
  keeps delivering after the member who made it has left.
- **Who reads the `url`.** A caller without `webhook.write` gets it as its
  scheme and host only. For many receivers the path is the credential.

### 8. Console

A project gets a Webhooks page: the list with each webhook's `status` and
last delivery, a form to add one, and a page per webhook to edit it, enable
or disable it, send a test, skip the event it is held at and rotate its
secret.

- The form chooses event types from the list Logs filters by, grouped the
  same way, or "All events".
- The secret is shown once, in a dialog after create and after rotate.

### 9. CLI

`zitadel webhook list`, `get`, `create`, `update`, `delete`,
`rotate-secret`, `test` and `skip`, by the grammar of
[ADR 064](064-cli-resource-commands.md). The CLI is what an agent drives
([SKILL.md](../../apps/cli/skills/zitadel-cli/SKILL.md)), so the commands
ship with the API and not after the console's page.

- **The secret is written, not printed.** `create` and `rotate-secret` put
  it in `.env.local` as `ZITADEL_WEBHOOK_SECRET`, or under the name
  `--secret-name` gives, and say where it went. A printed secret ends up in
  an agent's context and its transcript.
  - `--print-secret` prints it instead, and only then is it `data.secret`
    under `--json`.
  - No flag takes a secret.
  - Both commands send an `Idempotency-Key` (§3), so a retry after a lost
    response gets the same secret.
- **`zitadel webhook listen --forward-to <url>`** is the local loop. The CLI
  reads `GET /events` from now on and POSTs each event to the address, as
  §2's envelope, signed with a secret it makes for the run and prints.
  - It needs no webhook, so it works against every server, the hosted cloud
    included, which cannot reach a developer's machine.
  - The server sends nothing to a private address for it (§10).
  - `--event-types` filters as a webhook's `event_types` does.

### 10. A self-hosted server

Delivery needs nothing but the server and its database: no queue, no
function and no scheduler (§4). What a self-hosted server changes is which
endpoints a webhook may name. The defaults are the hosted cloud's, `https`
and public addresses only, and an in-cluster receiver or a developer's
machine is neither.

- **One setting, off.** `events.webhooks.allow_list` is the operator's and
  applies to webhooks only. It re-allows addresses and host names the deny
  list of ADR 061 blocks, in the form `httpclient.allow_list` takes.
  Deliveries are allowed what either list allows. The `url` stays `https`.
- **A developer's machine** gets events from `zitadel webhook listen` (§9),
  on the local runtime as on every other server. No server opens loopback.
- **Refused when written.** Create and update answer `webhook.invalid` for a
  `url` whose host is an address or a name the server would not deliver to.
  A name that only resolves to such an address is found at delivery.
- **Why a delivery got no response.** `last_error_reason` is set with
  `last_error_at` when `last_error_status` is null, and null otherwise:
  `blocked_address`, `dns`, `connect`, `tls`, `timeout` or `internal`. It is
  a closed list, never the client's error text, which holds the URL.
  - `internal` is a fault of the server's own before anything was sent, such
    as a secret it cannot decrypt (§3).
  - A refused redirect is a response: it is recorded by its `3xx` status,
    with no reason.
- **Delivery switched off.** With `events.webhooks.enabled: false` create,
  update and `rotate_secret` answer `webhook.delivery_disabled`. Reads and
  delete keep working, and the console says that the server sends nothing.
- **No proxy.** The egress client connects directly (ADR 061 decision 4), so
  a server that reaches the internet only through a proxy delivers to no
  webhook outside its network.
- **Certificates** are checked against the operating system's trust store.
  An operator adds a private authority there; the server has no setting.
- **Limits are constants.** Ten webhooks per project, the 10 second
  deadline and the 3 days before a webhook is disabled are the same on every
  server.

## Open questions

- **The hosted cloud's queue.** Vercel Queues is in beta, nothing has run
  against it yet, and
  [ADR 084](084-hosted-cloud-business-systems.md) decided against a queue of
  our own for usage. Here it is one message per project with something new,
  not one per event.
- **Throttling.** A webhook's events go out in order, one request at a time,
  and a `429` slows them (§4). A rate its owner sets on the webhook is not
  decided.
- **`http` inside a cluster.** A receiver that speaks only `http` behind
  `events.webhooks.allow_list` is not reachable. Allowing `http` for the
  addresses that list names would open it without opening `http` to a
  public address.

## Consequences

- A broken endpoint loses the events that age out of retention while it
  fails. `events_purged_undelivered` counts them, per ADR 049.
- One event an endpoint always refuses holds back the events after it until
  someone skips it (§4) or the webhook is disabled. Per-event retries would
  remove that and need a job per delivery
  ([ADR 065](065-background-jobs.md)).
- A role change: an editor who could manage webhooks needs the admin role.
- A webhook's page shows the last result, not a history of attempts.
- One new table on both dialects (Postgres and SQLite). `event_sinks`, its cursors and the
  operator's export are untouched.
- The shipper reads two sources: the operator's sinks with their cursor
  table, and webhooks with the cursor on the row.

## Rejected alternatives

- **A secret the caller chooses, or a `${{ NAME }}` variable.** A chosen
  secret can be weak and would pass through a command line or a file. A
  variable changes only with the next deploy, comes back with a rollback, and
  cannot hold the two secrets a rotation needs.
- **Stripe's `t=…,v1=…` header.** It carries the same HMAC. Standard Webhooks
  has verification libraries in most languages, so the SDKs need not ship one
  each.
- **A [CloudEvents](https://cloudevents.io/) body.** It names the same
  things otherwise (`specversion`, `source`, `time`), has no attribute for
  `actor` or `entity` but an extension, and signs nothing, so the Standard
  Webhooks headers would stay beside it. The fields map one to one, so a
  webhook could choose that body later.
- **No `status`, read from `enabled` and two timestamps.** Every client
  would compare `last_error_at` with `last_delivered_at` and get the `null`
  cases right on its own, and none could tell a person's disable from the
  server's or see that the project is unclaimed.
- **A nested `last_error`.** It restates three flat fields.
- **A `name`, unique in the project, to make create repeatable.** It is a
  second thing to choose beside `description`, and it does nothing for a
  lost rotate response. The `Idempotency-Key` covers both.
- **Refusing a rotation while the previous secret is valid.** The caller
  who lost the response gets a `409` and still has no secret.
- **Disabling nothing in a round in which most webhooks fail.** A project
  holds at most ten, so "most" is often one or two, and the fault it is
  meant for, one on the server's side, is not counted at all (§4).
- **`events.webhooks.allow_http`, and loopback opened on the local
  runtime.** `http` to an address the server may reach is readable on the
  way, and the hosted cloud could not reach a developer's machine either
  way. `zitadel webhook listen` gives the local loop everywhere.
- **A `verifyWebhook` helper in every SDK.** Standard Webhooks was chosen
  so that the SDKs need not ship one (above).
- **Webhooks as project-scoped rows of `event_sinks`**, with `sink_` ids, as
  ADR 049 sketched. It needs the unique key on a sink's URL taken apart, a
  second way to delete cursors and, on SQLite, both tables rebuilt, to save
  one table.
- **The event as `GET /events` returns it, as the body.** Its optional
  columns come and go, so no two types have the same keys, and a receiver
  written for one cannot rely on the next. It also sends every correlation
  column to an endpoint that mostly wants to know what happened to what.
- **The whole resource in `data`**, as Stripe's `data.object` is. It would
  send what the audit rules keep out of events, and cost a read per
  delivery.
- **`httpclient.allow_list` for a self-hosted server's private endpoints.**
  It also opens schema and identity-provider fetches to the same addresses,
  for every project on the server, and it does nothing about `http`.
- **A proxy for deliveries.** The dial-time address check would see the
  proxy, not the endpoint the proxy reaches (ADR 061 decision 4).
- **The client's error text as the reason.** It holds the URL, whose path or
  query may be a token.
- **Webhooks as release configuration.** The URL differs per environment, and
  a rollback would redirect events.

## Documentation impact

- [ADR 049](049-events-api-retention-export.md) gets an amendment note for §3,
  and [ADR 047](047-dialect-id-generation.md)'s registry the `hook` row.
- [`resource-map.md`](../design/api/resource-map.md),
  [`system-permission-catalog.md`](../design/api/system-permission-catalog.md)
  and [`events-catalog.md`](../design/api/events-catalog.md).
- On implementation: the spec, the CLI's
  [`SKILL.md`](../../apps/cli/skills/zitadel-cli/SKILL.md), and a docs page on
  verifying a signature.
- [`configuration.md`](../quick-start/configuration.md) for §10's setting
  and the missing proxy, and the signature guide, which should say
  "`https` and public addresses" of the hosted cloud only.
