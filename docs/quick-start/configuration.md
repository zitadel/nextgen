# Configuration

The server loads settings from a YAML file, environment variables, or both. Environment variables use the `NEXTGEN_`
prefix and nested keys use underscores.

Example file: [`docs/operations/nextgen.example.yaml`](../operations/nextgen.example.yaml).

## Server

| YAML key                 | Environment                      | Default                                                             | Description                                                                                            |
| ------------------------ | -------------------------------- | ------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `server.address`         | `NEXTGEN_SERVER_ADDRESS`         | `:8080`                                                             | Listen address                                                                                         |
| `server.data_dir`        | `NEXTGEN_SERVER_DATA_DIR`        | `nextgen-data` next to the binary                                   | Local runtime data root                                                                                |
| `server.master_keys`     | — (YAML only)                    | auto-generated AES-256 master key under `<server.data_dir>/master-keys` | Master keys that wrap each project's key encryption key (KEK); see [Encryption keys](#encryption-keys) |
| `server.generate_master_key` | `NEXTGEN_SERVER_GENERATE_MASTER_KEY` | `true`                                                          | Mint a master key when none is configured and the master key directory is empty; `false` (or `--disable-master-key-generation`) fails the start instead |
| `server.console_enabled` | `NEXTGEN_SERVER_CONSOLE_ENABLED` | `true`                                                              | Serve embedded management console                                                                      |
| `server.console_path`    | `NEXTGEN_SERVER_CONSOLE_PATH`    | `/ui/console`                                                       | Console URL prefix                                                                                     |
| `server.public_base`     | `NEXTGEN_SERVER_PUBLIC_BASE`     | `https://nextgen.zitadel.cloud`                                     | Public origin browsers reach this deployment at; feeds the claim and dashboard URLs. Set to `http://localhost:8080` when running the server locally by hand; the CLI runtime (`zitadel start`) sets it itself. With platform bootstrap on, it is the platform project's one primary origin, so servers sharing a database need the same value. |
| `server.console_origins` | `NEXTGEN_SERVER_CONSOLE_ORIGINS` | — (none) | Other origins the console is reached at, beside the origin of `server.public_base`, such as another hostname in front of the deployment. Like that origin, they may open any project's flow to preview its login; signing in to the platform project works only at `server.public_base`. A comma-separated list in the environment. |
| `server.request_id_header` | `NEXTGEN_SERVER_REQUEST_ID_HEADER` | — (unset)                                                      | A header a proxy in front of the server sets to its own ID for each request, such as Vercel's `x-vercel-id`. The server then uses `req_` and that ID in its logs, `X-Request-Id`, audit events and error pages. Set it only behind a proxy that overwrites the header, or a client chooses its own ID. |
| `server.idle_timeout`    | `NEXTGEN_SERVER_IDLE_TIMEOUT`    | `60s`                                                               | How long the server keeps a connection open while it waits for the next request. Behind a proxy that reuses its connections, set it above the proxy's own idle timeout, or to `0` to never close one: a `POST` the proxy sends as the server closes the connection ends as the proxy's 502. |
| `server.trusted_proxy_hops` | `NEXTGEN_SERVER_TRUSTED_PROXY_HOPS` | `0` | How many `X-Forwarded-For` entries the proxies in front of the server append, counted from the right. The caller's address is that entry, so one a client sent itself is ignored. `0` takes the first entry, for an edge that overwrites the header, such as Vercel's; behind a Google load balancer, which appends the client's address and its own, set `2`. Behind a proxy of your own in front of that balancer, the address recorded is that proxy's. |
| `server.tls.cert_file` | `NEXTGEN_SERVER_TLS_CERT_FILE`, or `TLS_CERT_FILE` | — (TLS off) | Path of the PEM certificate chain. Set it with `server.tls.key_file` and the server also serves HTTPS on `server.tls.address`. The file is read again when it changes, so a renewed certificate needs no restart; one that fails to load keeps the last good one. A pair that is missing or has expired when the server starts stops the start, plain listener included. `zitadel start` ignores these keys in `.env` files. A server that clients reach directly, with no proxy in front, has no one to overwrite `X-Forwarded-For`: a client can set it, so the addresses in audit events and rate limits are not reliable there. |
| `server.tls.key_file` | `NEXTGEN_SERVER_TLS_KEY_FILE`, or `TLS_KEY_FILE` | — (TLS off) | Path of the PEM private key of that certificate. Read from a file only, never inline. |
| `server.tls.min_version` | `NEXTGEN_SERVER_TLS_MIN_VERSION` | `1.2` | Lowest TLS version a client may use: `1.2` or `1.3`. |
| `server.tls.address` | `NEXTGEN_SERVER_TLS_ADDRESS` | `:8443` | Listen address of the HTTPS listener. |
| `server.tls.plain_disabled` | `NEXTGEN_SERVER_TLS_PLAIN_DISABLED` | `false` | Turn the plain HTTP listener on `server.address` off, to serve HTTPS only. Needs the certificate and key. |

## Console

| YAML key                    | Environment                          | Default | Description |
| --------------------------- | ------------------------------------ | ------- | ----------- |
| `console.analytics.enabled` | `NEXTGEN_CONSOLE_ANALYTICS_ENABLED`  | `true`  | Lets the console send its page views to Zitadel's product analytics. Off, the console sends nothing and stores no ID. [What it sends](../../apps/docs/content/docs/reference/cli/telemetry.mdx#the-console). |

## Platform

| YAML key                     | Environment                          | Default | Description                                                                                                                                            |
| ----------------------------- | ------------------------------------- | ------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `platform.bootstrap_project` | `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT`  | `false` | Provisions the well-known platform project (encryption/signing keys, default user schema, default login flow) when the server seeds: at startup, or in the `seed` command. Needed for `zitadel claim` and self-registration to work on this deployment. `zitadel start` turns it on itself; set it to `false` to opt out of the platform project and the local admin.   |
| `platform.operators`         | `NEXTGEN_PLATFORM_OPERATORS`          | (empty) | User ids, comma-separated in the environment, of the platform-project users who administer every project of the deployment ([ADR 075](../adrs/075-platform-operators.md)). Reconciled at every seeding (a start, or the `seed` command): listed users that exist are granted, and those an earlier list granted are revoked. Needs a platform project (`bootstrap_project`, or `project_id` set to `proj_platform`). |
| `platform.root_user_id`      | `NEXTGEN_PLATFORM_ROOT_USER_ID`       | (empty) | The root account ([ADR 098](../adrs/098-root-account-and-platform-admins.md)): the last-resort platform admin, a user of the platform project created by a bootstrap user file. Every seeding makes it a platform admin, listed in `platform.operators` or not, and only configuration manages it: the API deletes it, changes it or sets its credentials for no one, itself included. The seed and every server start fail when it is not a user of the platform project. Needs a platform project. |
| `platform.project_id`        | `NEXTGEN_PLATFORM_PROJECT_ID`         | (empty) | Empty, or `proj_platform`, the built-in platform project. Any other value stops the start: an ordinary project can't be the platform project, because its editors would write the sign-in setup of accounts that can be granted any project. Set to `proj_platform` without `bootstrap_project`, it keeps a platform project that an older bootstrap created on that project without seeding it. Empty and without `bootstrap_project`, the deployment has no platform project, and the Console signs in to the first project created ([Console ADR 0004](../../apps/console/docs/adrs/0004-console-deployment-modes.md)). |

On a server you start by hand (Docker Compose, or the Go binary), set both to
make claiming work against that deployment:

```sh
export NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=true
export NEXTGEN_SERVER_PUBLIC_BASE=http://localhost:8080
```

A runtime started by `zitadel start` needs neither: the CLI sets both values
itself and creates a local admin you reach with `zitadel console`.

The server seeds when it starts: it creates the platform project, deploys the
configuration it ships for it, imports the `--user-file` users and reconciles
`platform.operators`. A deployment with several replicas, or one whose
instances start on demand, can seed once as it deploys instead, with the same
configuration the servers read:

```sh
nextgen migrate
nextgen seed --user-file admin.json
nextgen server --seed=false
```

`seed` wraps the platform project's keys with the master key and never
generates one: give it the key the servers are configured with
([Encryption keys](#encryption-keys)). A server started with `--seed=false`
writes nothing by starting and refuses to start on a database nothing seeded.
It logs an error that starts `platform project:` when the console cannot sign
anyone in at its public base, which the next `seed` repairs. Write the flag
with `=`: `--seed false` is refused.

## OAuth

| YAML key             | Environment                  | Default | Description |
| -------------------- | ---------------------------- | ------- | ----------- |
| `oauth.enabled`      | `NEXTGEN_OAUTH_ENABLED`      | `false` | Serves the OAuth 2.0 authorization server: a project's [RFC 8414](https://www.rfc-editor.org/rfc/rfc8414) metadata at `/.well-known/oauth-authorization-server/oauth/<project_id>` and its endpoints under `/oauth/<project_id>`. A project's issuer answers only once the release deployed to that origin carries `oauth: { "enabled": true }`, except the JWKS at `/oauth/<project_id>/jwks`, which every existing project serves so tokens stay verifiable after a release turns OAuth off; with the switch off, those paths answer like any other path nothing serves. |
| `oauth.jwks_max_age` | `NEXTGEN_OAUTH_JWKS_MAX_AGE` | `5m`    | How long a verifier may cache a project's JWKS at `/oauth/<project_id>/jwks`, sent as its `Cache-Control` max-age in whole seconds. Must be `0` or at least `1s`; a number needs a unit, such as `300s`. |
| `oauth.client_document_hosts` | `NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS` | empty | With `oauth.client_documents`, the hosts whose client documents the platform project's issuer admits, as a list in YAML and separated by commas in the environment: `claude.ai,chatgpt.com`. A host is spelled as its client IDs spell it, in lower case and with `:port` only when they name one, and is matched whole: `claude.ai` does not admit `sub.claude.ai`. At most 64 hosts of at most 64 characters. Empty admits a document from any host. A document on a host not listed is never fetched, and a client whose host leaves the list is refused its next refresh. The list is deployed at start as the platform project's `client_admission` [policy](../design/policies/catalog.md#client_admission); a list no policy takes stops the start. |
| `oauth.consent_skip` | `NEXTGEN_OAUTH_CONSENT_SKIP` | `true` | Whether a remembered consent skips the consent step for a client whose identity is assured: one with a secret, or one whose answer goes to an https host off the person's device ([ADR 082](../adrs/082-oauth-and-oidc-server.md#amendment-2026-12-02-remembered-consent)). Off, every client is asked, with the person's last answer ticked. Turn it off while a deployment's people cannot reach revoking a consent; the hosted cloud runs with it off. |
| `oauth.first_party_clients` | `NEXTGEN_OAUTH_FIRST_PARTY_CLIENTS` | empty | The clients the platform project's issuer asks no consent, by client ID, as a list in YAML and separated by commas in the environment: the deployment's own, such as the Console's and the CLI's. On that issuer an application's `first_party` flag decides nothing, since an admin of the platform project may publish an application; every other project's issuer keeps the flag. Empty asks every client of the platform issuer for consent. A client with a metadata document is always asked for consent, so a URL here stops the start, as does a client named twice. |
| `oauth.client_documents` | `NEXTGEN_OAUTH_CLIENT_DOCUMENTS` | `true` | With `oauth.enabled`, the platform project's issuer serves a client nobody registered: one that presents the URL of its [client ID metadata document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/) as its `client_id`, as Claude, ChatGPT, Codex, VS Code and Zed do when they connect to the MCP endpoint. Such a client holds no secret, and the person is asked for consent on every sign-in. Set it to `false` and only the clients of the project's applications sign people in; the issuer's metadata then no longer lists `client_id_metadata_document_supported`. A customer project's issuer serves no such client either way. |

## Personal access tokens

A person of the platform project creates a personal access token for a CI
job or an agent with no person at hand: a bearer that acts as them, held to
the scopes it was given, for at most 90 days
([ADR 095](../adrs/095-personal-access-tokens.md)).

| YAML key                         | Environment                              | Default | Description |
| -------------------------------- | ---------------------------------------- | ------- | ----------- |
| `personal_access_tokens.enabled` | `NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED` | `false` | Lets a person create, list and revoke their personal access tokens (`/api/v1/platform/users/me/personal_access_tokens`), and the API and the MCP endpoint take one as `Authorization: Bearer`. Off, those operations answer `501` `not_implemented`, and a `zpat_…` bearer is refused as an unknown one. A server without a platform project serves none either way. |

## MCP

Experimental: its tools may change. The endpoint serves the API's operations
to an AI agent as [Model Context Protocol](https://modelcontextprotocol.io)
tools, one tool per operation ([ADR 092](../adrs/092-mcp-server.md)).

| YAML key           | Environment                | Default | Description |
| ------------------ | -------------------------- | ------- | ----------- |
| `mcp.enabled`      | `NEXTGEN_MCP_ENABLED`      | `true`  | Serves the MCP endpoint at `/api/v1/mcp`, over streamable HTTP without sessions. A client sends a project secret as `Authorization: Bearer`, the credential the API takes, and each tool call is that operation's own request with it, so the endpoint gives a caller nothing the API does not. Set it to `false` to answer the path as any unknown path of the API. |

- A client is shown the tools its credential's scopes cover: each operation
  names the scopes it needs in the API's OpenAPI document. No setting of the
  server adds or hides a tool. A project secret covers every scope, so a
  client that holds one is shown the tools that create, change and delete as
  well.
- An operation an application's backend calls while a user signs in is never
  a tool. One whose response carries a credential is a tool whose description
  says so: `publishApplication`, `createInvitation` and `createProjectClaim`.
  `buildRelease` is no tool either: its input alone, the files of
  `.zitadel/`, outweighs what a tool may cost every session. An agent
  publishes each kind of config with its own tool and calls `createRelease`.
- A tool that deletes, revokes, rolls back or deploys asks the person at the
  client to confirm first. A client that speaks a protocol revision before
  `2026-07-28` cannot be asked, and gets an error result that says nothing was
  sent. `cancelInvitation` is the exception: it is sent without the question,
  so that any client can end an invitation's link.
- The tools are built on the first request that carries a credential the
  server accepts, so a server no agent connects to pays nothing for them.
- With `oauth.enabled` on a server with a platform project, the endpoint
  also takes an access token that project's issuer signed for a person, held
  to the scopes it was issued with, and names its metadata
  (`/.well-known/oauth-protected-resource/api/v1/mcp`) in the challenge of a
  `401`. The issuer sends a person to the Console's sign-in page, which asks
  for their consent when the client is not the platform project's own. What a
  client still needs to get that far is in
  [ADR 092 §8](../adrs/092-mcp-server.md#8-a-persons-token-on-the-same-endpoint).
- Connect a client that sends a header, for example
  `claude mcp add --transport http zitadel http://localhost:8080/api/v1/mcp --header "Authorization: Bearer $ZITADEL_PROJECT_SECRET"`.

## Database

Configure exactly one dialect under `database:`, or omit it for the local
default.

| Backend        | When to use                                                        | Config key / env                                  |
| -------------- | ------------------------------------------------------------------ | ------------------------------------------------- |
| **SQLite**     | Local development, CLI binary runtime, small single-node / homelab | `database.sqlite` / `NEXTGEN_DATABASE_SQLITE`     |
| **PostgreSQL** | Production and Docker Compose                                      | `database.postgres` / `NEXTGEN_DATABASE_POSTGRES` |

When `database:` is omitted, the server uses **SQLite** at
`<server.data_dir>/zitadel.db` (local / homelab default).

Override examples:

```yaml
database:
  sqlite: ./nextgen-data/zitadel.db
```

```yaml
database:
  postgres: postgres://zitadel:zitadel@localhost:5432/nextgen?sslmode=disable
```

Or via environment:

```sh
export NEXTGEN_DATABASE_SQLITE='./nextgen-data/zitadel.db'
# or
export NEXTGEN_DATABASE_POSTGRES='postgres://zitadel:zitadel@localhost:5432/nextgen?sslmode=disable'
```

SQLite is intended for local development and small single-node deployments
(single-writer limits apply). Use PostgreSQL for production.
`IgnoreCase` string filters use SQLite's `LOWER()`, which only folds ASCII —
non-ASCII case folding (for example `Ü`/`ü`) can diverge from Postgres.

Migrations run automatically when the server starts.

## Sessions

| YAML key              | Environment                   | Default          | Description                                                                                      |
| --------------------- | ----------------------------- | ---------------- | ------------------------------------------------------------------------------------------------ |
| `session.default_ttl` | `NEXTGEN_SESSION_DEFAULT_TTL` | `24h`            | How long a session lasts after a completed sign-in, when the sign-in does not ask for a lifetime |
| `session.max_ttl`     | `NEXTGEN_SESSION_MAX_TTL`     | `720h` (30 days) | Longest lifetime a sign-in may ask for. `default_ttl` must not exceed it                         |

Both take Go durations (`90m`, `24h`, `168h`); there is no unit for days.

The lifetime starts when the sign-in completes (`POST /projects/{project_id}/sessions/exchange`). Using the session does not extend it. When
it runs out, the session cookie stops working, `GET /projects/{project_id}/sessions/me` answers `401`, and the user signs in again. A sign-in
can ask for another lifetime with the `ttl` field of the exchange, up to `session.max_ttl`; the SDKs do not set it.

An anonymous session, which a client can create before anyone signs in (`POST /projects/{project_id}/sessions`), lasts 10 minutes. This is
not configurable. When a sign-in completes on that session, it gets the full lifetime above.

```yaml
session:
  default_ttl: 168h # a week
  max_ttl: 720h
```

## Request audit events

| YAML key                    | Environment                         | Default | Description                                                     |
| --------------------------- | ----------------------------------- | ------- | --------------------------------------------------------------- |
| `events.request.flush_wait` | `NEXTGEN_EVENTS_REQUEST_FLUSH_WAIT` | `0s`    | How long a request waits for its audit event to be written      |

The server writes a request's audit event up to a second after the response,
many requests in one write. A server that runs only while it serves a request,
such as a Vercel function, may not get to that write before it is paused. Set
`flush_wait`, to `2s` for example, and a request ends once its event is
written, or after that long when the database does not answer. Requests in
flight together still share a write.

## Policy decision events

| YAML key                  | Environment                       | Default | Description                                  |
| ------------------------- | --------------------------------- | ------- | -------------------------------------------- |
| `events.policy.decisions` | `NEXTGEN_EVENTS_POLICY_DECISIONS` | `deny`  | Which policy decisions are written as events |

A project's policy decides on an operation such as setting a password. `deny`
writes a `policy.evaluate.denied` event for each refusal, `all` also writes
`policy.evaluate.allowed` for each operation the policy admits, and `none`
writes neither. An event is written when the policy decides, separately from
the operation, so it can be missing when the database does not answer, and an
admitted operation can still fail afterwards.

## Audit event retention

| YAML key                          | Environment                               | Default          | Description                                                    |
| --------------------------------- | ----------------------------------------- | ---------------- | -------------------------------------------------------------- |
| `events.retention.enabled`        | `NEXTGEN_EVENTS_RETENTION_ENABLED`        | `true`           | Delete audit events once they are older than the window        |
| `events.retention.window`         | `NEXTGEN_EVENTS_RETENTION_WINDOW`         | `720h` (30 days) | How long an event is kept after it was stored                  |
| `events.retention.interval`       | `NEXTGEN_EVENTS_RETENTION_INTERVAL`       | `1h`             | How often the server purges; the first purge runs as it starts |
| `events.retention.trigger_secret` | `NEXTGEN_EVENTS_RETENTION_TRIGGER_SECRET` | (empty)          | Leaves the schedule to a scheduler outside the server (below)  |

The server purges on its own timer. A server that runs only while it serves a
request, such as a Vercel function, can't keep a timer. Set `trigger_secret`
to at least 16 printable ASCII characters (`openssl rand -hex 32`), and the
server stops its timer and purges once per `GET` or `POST` to
`/cron/events-retention` that carries the secret as a bearer token:

```sh
curl -fsS -H "Authorization: Bearer $TRIGGER_SECRET" https://zitadel.example.com/cron/events-retention
# {"deleted":42}
```

- A request without the secret gets `401`, and a purge that fails `500`; the
  server's log says why.
- A purge that takes longer than 4½ minutes is cancelled and deletes nothing,
  so give the call that long.
- A missed call leaves its events to the next. Two calls at once are safe: the
  second deletes what the first left, or nothing.

The hosted cloud calls it from a Vercel Cron Job
([runbook](../runbooks/cloud.md#operating)).

## Webhook delivery

| YAML key                         | Environment                              | Default | Description                                                         |
| -------------------------------- | ---------------------------------------- | ------- | ------------------------------------------------------------------- |
| `events.webhooks.enabled`        | `NEXTGEN_EVENTS_WEBHOOKS_ENABLED`        | `true`  | Send each project's events to its webhooks                          |
| `events.webhooks.interval`       | `NEXTGEN_EVENTS_WEBHOOKS_INTERVAL`       | `5s`    | How often the server looks for events to send, besides its wake-ups |
| `events.webhooks.trigger_secret` | `NEXTGEN_EVENTS_WEBHOOKS_TRIGGER_SECRET` | (empty) | Leaves the schedule to a scheduler outside the server (below)       |
| `events.webhooks.wake.url`       | `NEXTGEN_EVENTS_WEBHOOKS_WAKE_URL`       | (empty) | Where a server with a trigger says a project has events to send     |
| `events.webhooks.wake.secret`    | `NEXTGEN_EVENTS_WEBHOOKS_WAKE_SECRET`    | (empty) | The bearer token of those calls                                     |

The server sends a project's events to the webhooks the project created with
`POST /projects/{project_id}/webhooks`, signed, and retries a webhook that fails. It reaches them
through the client the `httpclient` settings configure, so `deny_list` and
`allow_list` decide which addresses a webhook may name: a webhook to
`localhost` is refused unless `allow_list` holds it. With several servers on
one database, one of them sends each webhook's events at a time; keep their
clocks in step.

A deployment chooses one of three ways to start a delivery:

| Settings                       | An event is sent                                         | Retries and anything missed       | For                                                |
| ------------------------------ | -------------------------------------------------------- | --------------------------------- | -------------------------------------------------- |
| none (the default)             | as it is stored, within about a tenth of a second        | the server's timer, each `interval` | a server that runs until it is stopped             |
| `trigger_secret`               | at the scheduler's next call                             | the scheduler's next call         | a server that runs only while it serves a request  |
| `trigger_secret` and `wake.*`  | when what answers the wake hook calls the trigger for it | the wake hook, and the scheduler  | the same, with events sent soon after they happen  |

### The server's own timer

With no settings the server sends an event as soon as the request that caused
it has stored it: the server that stored it starts a round for that project.
Events stored within the same moment share a round, and a project gets at
most one such round a second. The timer still runs every `interval`: it makes
the retries, and sends what another server of the deployment stored while
this one held the webhook.

### A scheduler's trigger

As for the purge above, set `trigger_secret` to at least 16 printable ASCII
characters on a server that runs only while it serves a request. The server
then keeps no timer and sends once per `GET` or `POST` to
`/cron/events-webhooks` that carries the secret as a bearer token:

```sh
curl -fsS -H "Authorization: Bearer $TRIGGER_SECRET" https://zitadel.example.com/cron/events-webhooks
# {"webhooks":3}
curl -fsS -H "Authorization: Bearer $TRIGGER_SECRET" "https://zitadel.example.com/cron/events-webhooks?project_id=proj_…"
# {"webhooks":1}
```

- With `project_id` the call sends for that project's webhooks only. Without
  it, it sends for every project's.
- The answer counts the webhooks the call looked at, not the events it sent.
  `0` is no error: nothing was due, or another call holds the webhook.
- A request without the secret gets `401`. A webhook whose endpoint fails is
  not a failed call: the call fails with `500` only when the server can't read
  its webhooks.
- A call runs for at most 4½ minutes and works on one webhook for at most 30
  seconds. What is left waits for the next call.
- Without a wake hook an event waits for the next call, so call as often as
  the scheduler allows. Two calls at once are safe: each webhook is sent to
  by one of them.

### A wake hook

A scheduler that runs once a minute, or once an hour, makes a webhook that
late. Set `wake.url` and `wake.secret` beside `trigger_secret`, and the server
tells that URL when a project has events to send:

```http
POST /your/wake/endpoint
Authorization: Bearer <events.webhooks.wake.secret>
Content-Type: application/json

{ "project_id": "proj_…", "not_before": "2026-11-11T10:00:05Z" }
```

What answers there calls `/cron/events-webhooks?project_id=…` with the trigger
secret: at once, or at `not_before` when the body has it. Put a queue in
between, so that a call the server refuses is made again.

- `not_before` is present after a delivery failed, and names when the next
  attempt is due. The server makes no attempt before that time, whenever it is
  called.
- The call carries no event. The events and each webhook's position are in
  the database, so a call that is lost, doubled or late changes when an event
  is sent, never which. Keep a scheduler calling the trigger without
  `project_id`, once an hour for example, for whatever a lost call left.
- The server calls only for a project that has an enabled webhook taking one
  of the event types just stored. It remembers a project's webhooks for 5
  seconds, so the first event after a webhook is created on another server
  may not be announced; the next one is.
- The call is made in the request that stored the event, after the event is
  committed, and never fails it. It takes at most 2 seconds; after a call
  that fails, the server makes none for 10 seconds.
- A round also calls the hook when it ends with events left: those past its
  4½ minutes or a webhook's 30 seconds, and those stored while it worked.
- Answer with any `2xx`. `wake.url` is `https` and yours, so the server calls
  it with its ordinary client, not the one `httpclient` restricts.
- `wake.url` without `trigger_secret` is refused at startup, as is a
  `wake.secret` under 16 printable ASCII characters.

The hosted cloud answers the hook with a Vercel queue
([runbook](../runbooks/cloud.md#webhook-delivery)).

## Telemetry identity

| YAML key                          | Environment                               | Default             | Description                                     |
| --------------------------------- | ----------------------------------------- | ------------------- | ----------------------------------------------- |
| `instrumentation.service_name`    | `NEXTGEN_INSTRUMENTATION_SERVICE_NAME`    | `Zitadel`           | `service.name` of every span, metric and log    |
| `instrumentation.service_version` | `NEXTGEN_INSTRUMENTATION_SERVICE_VERSION` | the release version | `service.version` of every span and log         |

- `service_version` tells deployments apart where many deployments ship one
  release, such as one per commit: a backend compares a
  deployment with the one before it by this version. Metrics leave it out:
  as a metric tag it would start new series of every instrument with each
  deployment.
- A binary built with a commit stamped in also names it and the repository,
  as `vcs.ref.head.revision` and `vcs.repository.url.full`: the attributes
  a backend links a span or an error to its source code by.

## Telemetry on a paused host

| YAML key                     | Environment                          | Default | Description                                                           |
| ---------------------------- | ------------------------------------ | ------- | --------------------------------------------------------------------- |
| `instrumentation.idle_flush` | `NEXTGEN_INSTRUMENTATION_IDLE_FLUSH` | `0s`    | Bound of the export started by the request after the server went idle |

- A host that pauses an instance once no request is in flight, such as a
  Vercel function, pauses it in the middle of an export, and what that
  export carried is lost. With `idle_flush` set, to `1m` for example, the
  request that follows one that left the server idle starts an export of
  the spans and metric points the server holds, in the background, so it
  runs while that request holds the instance. No response waits for
  telemetry.
- `idle_flush` bounds that export. One that fails, or outlasts the
  bound because the host paused it, logs `telemetry flush failed`, and
  what it carried is lost. The spans of the request that left the server
  idle wait for the next request, or for the flush on SIGTERM when the
  host shuts the instance down. The OTLP exporters and the span batcher
  bound each export on their own (`OTEL_EXPORTER_OTLP_TIMEOUT`, 10 s, and
  `OTEL_BSP_EXPORT_TIMEOUT`, 30 s): raise them to `idle_flush` too, or a
  shorter pause still drops the export.
- What a handler still waits for after writing its response (the
  request's audit write, `events.request.flush_wait`) still runs before
  the response ends. A response with a declared `Content-Length` could
  otherwise reach the client whole before that, so its last byte waits
  until the handler has returned. Headers and the rest of the body stream
  as usual.

## Logging

| YAML key                                     | Environment                                          | Default                                       | Description                                                 |
| -------------------------------------------- | ---------------------------------------------------- | --------------------------------------------- | ----------------------------------------------------------- |
| `instrumentation.log.level`                  | `NEXTGEN_INSTRUMENTATION_LOG_LEVEL`                  | `info`                                        | Minimum log level                                           |
| `instrumentation.log.format`                 | `NEXTGEN_INSTRUMENTATION_LOG_FORMAT`                 | `text`                                        | Log output encoding                                         |
| `instrumentation.log.streams`                | `NEXTGEN_INSTRUMENTATION_LOG_STREAMS`                | `[runtime, ready, request, service, storage]` | Which log streams are enabled                               |
| `instrumentation.log.add_source`             | `NEXTGEN_INSTRUMENTATION_LOG_ADD_SOURCE`             | `true`                                        | Record the file and line that wrote each log line on stderr |
| `instrumentation.log.errors.report_location` | `NEXTGEN_INSTRUMENTATION_LOG_ERRORS_REPORT_LOCATION` | `true`                                        | Record where each error was created                         |
| `instrumentation.log.errors.stack_trace`     | `NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE`     | `false`                                       | Capture a stack trace when an error is created              |

`level`, `format`, and each entry of `streams` accept either their documented
string name (below) or the underlying numeric value; string values are
resolved case-insensitively via each type's `encoding.TextUnmarshaler`.

- `level`: `debug`, `info`, `warn`, `error` (`zlog.Level` is `slog.Level`
  under the hood, so an offset suffix like `warn+4` is also accepted; the
  GCP-only severities — notice, critical, alert, emergency — have no string
  form and must be set by their numeric value).
- `format`: `disabled`, `text`, `json`, `gcp`, `gcp_error_reporting`.
- `streams`: `runtime`, `ready`, `request`, `service`, `storage`.

`errors.report_location` and `errors.stack_trace` feed the error line that the
server logs once per failed API call. Location is one `runtime.Caller` and is
cheap. A stack is one `debug.Stack()` per error and is expensive on busy
servers. The error line includes it only at `error` level, so 4xx answers
never carry one there; other log lines that carry a `domain.Error` include it
whenever it was captured. Stack capture is off by default. The location and
the request id already point at the line where the error was created and at
the request that failed, so turn it on only while debugging a problem.

```yaml
instrumentation:
  log:
    level: debug
    format: json
    streams: [request, service]
    errors:
      report_location: true
      stack_trace: true
```

## Tracing

| YAML key                                        | Environment                                             | Default | Description                                    |
| ----------------------------------------------- | ------------------------------------------------------- | ------- | ---------------------------------------------- |
| `instrumentation.trace.exporter.type`           | `NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE`           | unset   | Where spans are sent                           |
| `instrumentation.trace.exporter.endpoint`       | `NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_ENDPOINT`       | unset   | Collector address for `grpc` and `http`        |
| `instrumentation.trace.exporter.insecure`       | `NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_INSECURE`       | `false` | Plain-text connection for `grpc` and `http`    |
| `instrumentation.trace.exporter.batch_duration` | `NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_BATCH_DURATION` | `5s`    | Longest wait before buffered spans are sent    |
| `instrumentation.trace.fraction`                | `NEXTGEN_INSTRUMENTATION_TRACE_FRACTION`                | `1.0`   | Share of incoming requests that are traced     |
| `instrumentation.trace.trust_remote_spans`      | `NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS`      | `false` | Continue the caller's trace from `traceparent` |

- `exporter.type`: `none`, `stdout`, `stderr`, `grpc`, `http`, `google` (set
  `exporter.google_project_id`), `auto`.
- Spans are exported only when an exporter type is set and is not `none`.
  Without an exporter, requests are still sampled at `fraction` and get trace
  and span IDs, so exported log records can still be grouped by request. The
  spans themselves are dropped.
- `auto` reads the standard OpenTelemetry environment variables
  (`OTEL_TRACES_EXPORTER`, `OTEL_EXPORTER_OTLP_ENDPOINT`, and the others). When
  none of them is set, no spans are exported.
- `exporter.batch_duration` is the longest a span waits in the buffer before
  it is sent. Left unset, the OpenTelemetry default applies:
  `OTEL_BSP_SCHEDULE_DELAY` in milliseconds, or 5 seconds. The SDK takes
  `OTEL_BSP_SCHEDULE_DELAY=0` as is, which keeps a CPU core busy.
- A traced request keeps all of its spans, including one span per database
  statement. On PostgreSQL each query on the wire has a `pgx.query` span of
  its own, with the first word of the statement (`SELECT`, `INSERT`, `BEGIN`,
  `COMMIT`) as `db.operation.name`, and a wait of a millisecond or more for a
  pooled connection has a `pgx.acquire` span. No span carries SQL text,
  arguments or error messages.
- Every request has one server span, with `http.request.method` and
  `http.response.status_code`. It starts before any middleware runs and ends
  when the response is written. The span of an API operation is named after
  the operation (`GetMyUser`) and carries `http.route`. The span of any other
  request, such as a `404`, a `405`, the OpenAPI document or a console file,
  is named after its method and has no `http.route`.
- A request to the MCP endpoint also carries its JSON-RPC method as
  `mcp.method.name` (`tools/list`, `tools/call`), or `_OTHER` for a method
  the MCP specification does not name, so a tool call can be measured apart
  from the lists that share its route.

With `trust_remote_spans` off (the default), an incoming `traceparent`,
`tracestate` or `baggage` header is ignored and every request starts a new
trace, sampled by `fraction`.

With it on, the server span becomes a child of the caller's span and joins the
caller's trace ID. That also trusts the caller's sampled flag: a caller that
sends `sampled=1` is recorded and exported **whatever `fraction` says**, and
so is everything ZITADEL does for that request. A caller that sends
`sampled=0` is still sampled by `fraction`. Turn it on only when ZITADEL sits
behind a proxy, gateway or mesh you control that strips or overwrites these
headers at the edge, never when untrusted callers can reach ZITADEL directly,
because any of them could force every request to be recorded. The decision is
recorded in [ADR 080](../adrs/080-incoming-trace-context.md).

```yaml
instrumentation:
  trace:
    fraction: 0.01
    exporter:
      type: grpc
      endpoint: otel-collector:4317
      insecure: true
      batch_duration: 5s
```

## Metrics

| YAML key                                            | Environment                                                 | Default | Description                                     |
| --------------------------------------------------- | ----------------------------------------------------------- | ------- | ----------------------------------------------- |
| `instrumentation.metric.exporter.type`              | `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE`              | unset   | Where metrics are sent                          |
| `instrumentation.metric.exporter.endpoint`          | `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_ENDPOINT`          | unset   | Collector address for `grpc` and `http`         |
| `instrumentation.metric.exporter.insecure`          | `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_INSECURE`          | `false` | Plain-text connection for `grpc` and `http`     |
| `instrumentation.metric.exporter.batch_duration`    | `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_BATCH_DURATION`    | `60s`   | Interval between exports for push exporters     |
| `instrumentation.metric.exporter.google_project_id` | `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_GOOGLE_PROJECT_ID` | unset   | Google Cloud project for the `google` exporter  |
| `instrumentation.metric.drop`                       | `NEXTGEN_INSTRUMENTATION_METRIC_DROP`                       | unset   | Instruments that record and export nothing      |

- `exporter.type`: `none`, `stdout`, `stderr`, `grpc`, `http`, `google` (set
  `exporter.google_project_id`), `prometheus`, `auto`.
- `prometheus` serves the metrics at `GET /metrics` on the main address
  (`server.address`), the way the original Zitadel did. Any other exporter
  type answers 404 there. The endpoint has no authentication: scrape it from
  inside the network and block `/metrics` at the public ingress.
- On Kubernetes, a Prometheus Operator `ServiceMonitor` scrapes it through the
  Service port that maps to `server.address`, with `path: /metrics` and the
  default `http` scheme. Set the exporter type to `prometheus` on the pods (or
  `OTEL_METRICS_EXPORTER=prometheus` with the type `auto`), or the scrape gets a 404 and the target shows as down.
- Metrics are exported only when an exporter type is set and is not `none`.
  Without one, nothing is recorded: every instrument reports itself disabled,
  and the code that would measure a statement skips the work. With one, every
  statement pays the stack walk that names it, a clock read and a histogram
  record, on every request, whether tracing samples it or not.
- `auto` reads the standard OpenTelemetry environment variables
  (`OTEL_METRICS_EXPORTER`, `OTEL_EXPORTER_OTLP_ENDPOINT`, and the others).
  When none of them is set, no metrics are exported.
- `prometheus` serves the metrics on `GET /metrics` of the main address, as
  described above. The standard OpenTelemetry variable does the same: `auto`
  with `OTEL_METRICS_EXPORTER=prometheus` is the same as
  `exporter.type: prometheus`, so `NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE=prometheus`
  and `OTEL_METRICS_EXPORTER=prometheus` (with the type `auto`) are two ways to
  set one thing. When `OTEL_EXPORTER_PROMETHEUS_HOST` or
  `OTEL_EXPORTER_PROMETHEUS_PORT` is set, or the value is a list that names
  Prometheus beside OTLP, the OpenTelemetry SDK keeps its own
  listener, on `localhost:9464` or the host and port those two variables name,
  and `/metrics` on the main address answers 404.
- `drop` lists instruments by name, comma-separated in the environment, for
  a backend that bills per series. A dropped instrument records nothing; a
  statement outside a traced request then also skips the stack walk that
  names it. With tracing on, the spans cover what the two duration
  histograms measure: every request and every storage statement is a span,
  timed and named the same way, though only for the requests the trace
  fraction samples. A name that is not one of the instruments below, or
  one of the API's request instruments, stops the server from starting.
- `exporter.batch_duration` is how often a push exporter (`stdout`, `stderr`,
  `grpc`, `http`, `google`) sends what it collected. Left unset, the
  OpenTelemetry default applies: `OTEL_METRIC_EXPORT_INTERVAL`, or 60 seconds.
  `prometheus` is scraped and ignores it. `auto` ignores it too: an OTLP
  exporter it picks sends at `OTEL_METRIC_EXPORT_INTERVAL`, and its Prometheus
  exporter is scraped.

```yaml
instrumentation:
  metric:
    exporter:
      type: grpc
      endpoint: otel-collector:4317
      insecure: true
      batch_duration: 30s
```

### What is measured

Every instrument carries only what is listed here. No attribute identifies a
user, project, session, token or request, and the attributes marked "fixed in
code" take names from the code (a statement method, an event type, a cache),
never from data. The API's request instruments (`ogen.server.request_count`,
`ogen.server.errors_count` and `ogen.server.duration`, which records in
milliseconds with the SDK's default buckets) carry
the operation (`oas.operation`), the method (`http.request.method`), the
route template (`http.route`, as in `/users/{user_id}`) and the status
(`http.response.status_code`), never the request path. A request that
reached its operation at the root path rather than under `/api/v1`, which the
API answers until 1.0.0, also carries `zitadel.api.root_path` (`true`).
Should an attribute ever follow the data anyway, each instrument holds at most 2000 series: past
that, new attribute combinations land on one series marked
`otel.metric.overflow=true` instead of becoming series of their own. The
limit is the OpenTelemetry SDK's default; `OTEL_GO_X_CARDINALITY_LIMIT`
changes it.

The instruments below record durations in seconds, with buckets from 100µs
to 60s. In
Prometheus, a dot becomes an underscore, a duration gets a `_seconds` suffix
and a counter a `_total` suffix: `db.client.operation.duration` is
`db_client_operation_duration_seconds`, and `zitadel.auth.attempt.outcomes`
is `zitadel_auth_attempt_outcomes_total`.

| Instrument | Type | Unit | Attributes | What it measures |
| --- | --- | --- | --- | --- |
| `db.client.operation.duration` | histogram | `s` | `db.system.name`: `postgresql`, `sqlite`; `db.query.summary`: fixed in code | Duration of one storage statement call, including any wait for a pooled connection. PostgreSQL and SQLite time a query until it returns, before its rows are read, and PostgreSQL a single-row read until it is scanned. With a metric exporter configured, every statement pays for this: the stack walk that names it, a clock read and a histogram record, on every request, whether tracing samples it or not. |
| `db.client.connection.count` | updowncounter | `{connection}` | `db.client.connection.pool.name`: `postgres`, `sqlite`; `db.client.connection.state`: `idle`, `used` | Connections of a database pool, by state. |
| `db.client.connection.max` | updowncounter | `{connection}` | `db.client.connection.pool.name`: `postgres`, `sqlite` | The most connections a database pool will open. |
| `zitadel.auth.credential.validation.duration` | histogram | `s` | `result`: `valid`, `revoked`, `invalid`, `error` | Duration of validating a bearer credential: decrypting it, checking its claims and, for a revocable one, reading its token record. |
| `zitadel.auth.token.revocation_checks` | counter | `{check}` | `result`: `active`, `revoked`, `error` | Token record lookups made to see whether a credential was revoked. Credentials that cannot be revoked, or that carry no token id, are not checked and not counted. |
| `zitadel.auth.password.verification.duration` | histogram | `s` | `purpose`: `login`, `history`; `result`: `match`, `updated`, `mismatch`, `error`, `busy` | Duration of verifying a password against its stored hash. `updated` is a match on a hash outdated for the project's method, so the verify also computed (or attempted) a new hash: two hashes for one sign-in; it occurs for the `login` purpose only. |
| `zitadel.auth.attempt.outcomes` | counter | `{proof}` | `check`: `user`, `password`, `passkey`, `passkey_registration`; `result`: `success`, `rejected`, `error`, `busy` | Authentication proofs verified through auth attempts, by kind of proof and outcome. SSO sign-ins are not counted. |
| `zitadel.crypto.key_chain.resolution.duration` | histogram | `s` | `key.kind`: `master`, `project` | Duration of unwrapping an encryption key that was not in the crypter cache, including resolving any wrapping key that is not cached either. Only a resolution that produced a crypter is recorded; a failed unwrap is not. Reading the key row is a storage statement and is part of db.client.operation.duration. |
| `zitadel.flow.step.transitions` | counter | `{transition}` | `operation`: `start`, `submit`, `render`; `result`: `step`, `complete`, `error` | Flow engine operations, by entry point and where they left the flow. Step names are defined per project and are deliberately not an attribute. |
| `zitadel.audit.insert.duration` | histogram | `s` | `source`: `request`, `event` | Duration of one audit insert: a single event in its transaction, or one attempt to write a batch of buffered request events (a retried batch is timed per attempt). |
| `zitadel.audit.events.written` | counter | `{event}` | `type`: fixed in code | Audit events handed to storage successfully, by event type. An event written inside a transaction that later rolls back is still counted. |
| `zitadel.webhook.deliveries` | counter | `{delivery}` | `result`: `delivered`, `failed` | Attempts to deliver an event to a project's webhook, by how they ended. A retry is an attempt of its own. Events sent to the sinks of `events.export` are not counted. |
| `zitadel.mcp.tool.calls` | counter | `{call}` | `result`: `success`, `failed`, `invalid`, `outside`, `held`; `mcp.revision`: `can_ask`, `cannot_ask` | Tool calls on the MCP endpoint, one per tools/call request for a tool the endpoint offers, by what became of them and whether the client's protocol revision can ask its user. A call that needs its user's yes counts twice: `held` when it is answered with the question, then again when the client sends it with the answer. A name no tool has is refused by the protocol library and not counted. The tool and the client's name are deliberately not attributes; the call's request.api event records them. |
| `zitadel.mcp.confirmations` | counter | `{call}` | `result`: `asked`, `accepted`, `declined`, `cannot_ask`, `unasked` | MCP tool calls that need their user's yes, by what became of the question. One call usually counts twice: `asked`, then `accepted` or `declined` when the client sends it again. |
| `zitadel.jobs.taken` | counter | `{job}` | `name`: fixed in code | Jobs leased for Perform by the Engine, by handler name. DeadOnTake expiries are not counted here. |
| `zitadel.jobs.completed` | counter | `{job}` | `name`: fixed in code | Jobs whose Perform succeeded and Complete matched the lease token, by handler name. |
| `zitadel.jobs.failed` | counter | `{job}` | `name`: fixed in code | Jobs whose Perform returned an error and Fail was applied, by handler name. |
| `zitadel.jobs.dead` | counter | `{job}` | `name`: fixed in code | Queued jobs that Fail moved to dead (max_attempts reached), by handler name. |
| `zitadel.jobs.expired` | counter | `{job}` | `name`: fixed in code | Queued jobs Take marked dead for past not_after without Perform (DeadOnTake), by handler name. |
| `zitadel.jobs.perform.duration` | histogram | `s` | `name`: fixed in code | Duration of one handler Perform, by handler name. |
| `zitadel.jobs.take.lag` | histogram | `s` | `name`: fixed in code | Wall time from the job's run_at until Take leased it for Perform, by handler name. |
| `zitadel.cache.lookups` | counter | - | `cache`: fixed in code; `result`: `hit`, `miss` | Cache lookups, split into hits and misses. |
| `zitadel.cache.evictions` | counter | - | `cache`: fixed in code | Entries dropped from a cache because it was full. |
| `zitadel.cache.entries` | gauge | - | `cache`: fixed in code | Entries currently held in a cache. |
| `zitadel.password_hashing.in_flight` | gauge | - |  | Password hashes currently running. |
| `zitadel.password_hashing.waiting` | gauge | - |  | Password hashes waiting for a slot. |
| `zitadel.password_hashing.memory_reserved` | gauge | `By` |  | Memory the running password hashes are budgeted to use. |
| `zitadel.password_hashing.rejected` | counter | - |  | Password hashes refused because no slot freed up within the configured wait. |
| `zitadel.password_hashing.wait_duration` | histogram | `s` |  | Time a password hash waited for a slot, whether it got one or not; 0 when one was free. |

## Config file search paths

When `-c` is not passed, the server looks for `nextgen.yaml` in:

- `.`
- `./config`
- `/etc/nextgen`

## Encryption keys

The server wraps every project's key encryption key (KEK) with one or more master keys, configured under
`server.master_keys`:

```yaml
server:
  master_keys:
    # Each key is keyed by its ID; the ID identifies which key wrapped a value.
    master-key:
      use_for_encryption: true
      # An AES-256 key as a JWK inline ...
      private_key: '{"kty":"oct","alg":"A256KW","use":"enc","k":"<32 random bytes, base64url>"}'
      # ... or point at a file instead of inlining:
      # file: /etc/nextgen/keys/master-key.jwk
```

Exactly one key must be marked `use_for_encryption: true`.

Master keys are AES-256 (`A256KW` key wrap), which stays safe against a quantum computer. Legacy RSA keys (PEM incl.
OpenSSH, or an RSA JWK) are still accepted so existing deployments keep decrypting, and the server warns while one is the
encryption key; see [Rotating from an RSA master key](../operations/encryption-keys.md#rotating-from-an-rsa-master-key).

For local development, leave `server.master_keys` unset and persist
`server.data_dir`: the server generates an AES-256 master key at
`<server.data_dir>/master-keys/master-key.jwk` and reuses it on subsequent starts. A data directory that already holds
the RSA `master-key.pem` an older server generated keeps using it.

For anything else, turn that generation off with `server.generate_master_key: false` (or
`--disable-master-key-generation`, which outranks the file and the environment). A start with no key then fails with an
error naming the directory it looked in, instead of minting a key. This matters most on ephemeral storage: without the
guard every instance and every revision mints its own key, and a project KEK wrapped by one of them cannot be unwrapped
by the next — a failure that surfaces later, as data that cannot be decrypted.

`server.master_keys` cannot be set from the environment: it is a map keyed by key id, and environment variables cannot
populate map keys. `NEXTGEN_SERVER_MASTER_KEYS_*` variables are ignored, and the server logs a warning naming them at
startup. Use the config file, or mount the key file into `<server.data_dir>/master-keys/`, where it is picked up by
file name.

To rotate the master key, add a new key marked `use_for_encryption: true` and keep the previous key (s) (as extra
entries or as files in the master key directory) for decryption; existing project KEKs are re-encrypted under the new
master key on the next start. For shared or production deployments, provide the key material through managed secrets
rather than committing it to source control.

Files in `<server.data_dir>/master-keys/` are merged into `server.master_keys` on every start, even when the setting is
configured explicitly. A file whose name matches a config entry's ID replaces that entry outright, dropping an inline
`private_key` and `use_for_encryption` — so keep the master key directory empty when you configure keys yourself, and
never name an entry after a file that could appear there.

For the full picture — the key envelope, key generation, the master-key-directory discovery rules, and the rotation
procedure — see [Encryption keys (master key / project KEK)](../operations/encryption-keys.md).
