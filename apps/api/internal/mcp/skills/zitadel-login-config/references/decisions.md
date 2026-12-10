# Decide what a caller may do through an API

An API in an application's `apis` lists the actions Zitadel decides, each
with rules. They are part of the login config: `applyLoginConfig` makes them
live, `undoLoginConfig` takes them back.

How one call is decided:

```mermaid
flowchart TD
  call["Agent calls a tool<br/>refund_order(order_id, amount)"] --> decided["Your API: zitadel.decided(caller, action, context, run)"]
  decided --> post["POST /decisions<br/>token, api, action, context"]
  post --> rules{"First rule whose when holds"}
  rules -->|allow| run["run() once, within 5 minutes"]
  rules -->|"deny, or no rule holds"| denied["ZitadelDenied<br/>the action does not run"]
  rules -->|ask| pending["ZitadelApprovalPending<br/>the agent shows the person approval.url"]
  pending --> page["Approval page: each approver signs in afresh<br/>with a passkey or single sign-on"]
  page -->|declined, or 24 hours pass| denied
  page -->|enough approvals| resume["Agent calls the tool again with decision_id<br/>GET /decisions/{id} answers allowed"]
  resume --> run
  run --> outcome["POST /decisions/{id}/outcome<br/>succeeded or failed"]
  post -.-> events[("authz events:<br/>decision.allowed, .denied, .asked,<br/>approval.answered, outcome.reported,<br/>outcome.unknown")]
  page -.-> events
  outcome -.-> events
```

An action and its rules:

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
  `caller.delegated`, `caller.scopes`, `action.name`, `action.api` and
  `resource`. A call that leaves out a key (or `resource`) a rule reads is
  refused with `dec.invalid` and records nothing, so have the API send every
  key its rules read.
- `allowed(relation, object)` asks the project's authorization model whether
  the caller holds the relation, for example
  `allowed("can_refund", "order:" + context.order_id)`; see the
  zitadel-authorization skill.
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

An answered decision (`allow`, `deny`, and an `ask` once it closes) carries
`receipt`, a JWS signed with the project's keys: store it with what the API
did, as proof of who allowed it. It is never a token.

In a TypeScript server, `@zitadel/sdk-resource` makes these calls:
`createZitadelResource({ issuer, resource, clientId, clientSecret })`, then
`zitadel.decided(caller, action, context, run, decision_id ? { decisionId } : {})`.
It runs `run(receipt)` once on allow and reports the outcome, throws
`ZitadelDenied` (with `receipt`) on deny, and `ZitadelApprovalPending` (`url`,
`decisionId`) on ask. Store the receipt with what the action did;
`zitadel.verifyReceipt(receipt, { context })` checks it later without calling
Zitadel. To learn when an approval is decided without the person telling
the agent, point a webhook destination at the server: `authz.approval.closed`
(`decision_id`, `status` granted, declined or expired) arrives there, and
`zitadel.verifyEvents(request, { secret })` checks the delivery's signature. In an MCP
server, wrap the tool in `mcp.tool({ scope }, ...)` and give it an optional
`decision_id` input, so the agent can resume after the approval.

These calls are not tools of this server: the API's backend makes them, not
you. Every decision and outcome is an event in the `authz` category; read
them with `listEvents`, and one decision's events with its `correlation_id`.
