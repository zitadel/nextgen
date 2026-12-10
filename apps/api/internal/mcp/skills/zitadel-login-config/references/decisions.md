# Decide what a caller may do through an API

An API in an application's `apis` lists the actions Zitadel decides, each
with rules. They are part of the login config: `applyLoginConfig` makes them
live, `undoLoginConfig` takes them back.

```json
"actions": [
  {
    "name": "refund.create",
    "description": "Refund an order",
    "scope": "refunds.write",
    "context": {"amount": "number", "currency": "string", "order_id": "string"},
    "rules": [
      {"name": "small", "when": "context.amount <= 500", "decide": "allow"},
      {"name": "medium", "when": "context.amount <= 5000", "decide": "ask", "approvals": 1},
      {"name": "large", "decide": "deny"}
    ]
  }
]
```

- The first rule whose `when` holds decides; with none, the answer is deny.
  A rule without `when` matches always, so put it last: a rule after it is
  refused.
- `when` is CEL over `context.<key>`, `caller.user_id`, `caller.client_id`,
  `caller.delegated`, `caller.scopes`, `action.name` and `action.api`. A call
  that leaves out a key a rule reads is refused with `dec.invalid` and records
  nothing, so have the API send every key its rules read.
- `context` declares every key the API sends, typed `string`, `number` or
  `boolean`; a call with another key or type is refused.
- `ask` waits for `approvals` people (1 to 5); only `ask` takes `approvals`.
- A caller whose token lacks `scope`, or acts for a user through a delegation
  that ended, is denied whatever the rules say.

## Who approves

An `ask` waits for people who hold `approver` on the API. Make one with
`createGrant` on the project, naming the API by its identifier and one of the
project's own users or teams (not a console admin):

```json
{"relation": "approver", "api": "https://shop.example/mcp", "team": {"name": "support-leads"}}
```

`queryGrants` lists approvers beside the roles (`relation` `approver`, with
`api`); `deleteGrant` removes one. Neither the user an agent acts for nor the
agent itself may approve its own request. An approver confirms with a passkey
or a single sign-on within the last 5 minutes.

## The API's backend asks

The API's server calls `POST /decisions` with HTTP Basic as one of the API's
`clients`, sending the access token it received, the API's `identifier`, the
action, its context, and optionally the resource:

```json
{"token": "<access token>", "api": "https://shop.example/mcp", "action": "refund.create",
 "context": {"amount": 600, "currency": "USD", "order_id": "ord_42"}, "resource": "order:ord_42"}
```

- `allow`: run the action once before `expires_at`, then send its outcome to
  `POST /decisions/{decision_id}/outcome` as `{"outcome": "succeeded"}` or
  `"failed"`. An allowed decision with no outcome is recorded as `unknown`.
- `deny`: do not run it.
- `ask`: show the person `approval.url`, and read the decision with
  `GET /decisions/{decision_id}` until it is `allowed`, `declined` or
  `expired`. The URL is the approval page in Zitadel's console
  (`<server>/console/approvals/{approval_id}`): an approver signs in there
  afresh on the project's own sign-in, with a passkey or the company's
  identity provider, and approves or declines. Nothing in the app has to
  serve it; send people there.

These calls are not tools of this server: the API's backend makes them, not
you. Every decision and outcome is an event in the `authz` category; read
them with `listEvents`, and one decision's events with its `correlation_id`.
