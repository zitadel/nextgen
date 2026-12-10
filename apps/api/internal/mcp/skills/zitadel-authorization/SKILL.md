---
name: zitadel-authorization
description: >-
  Give an app its own permissions: write the project's authorization model
  (OpenFGA DSL 1.1) into the login config, write relations about the app's
  objects (stores, orders, documents), and check whether a user, a team's
  members or a client may do something. Read it before you set
  `authorization` in applyLoginConfig or call writeRelations.
---

# Model who may do what in an app

A project can hold its own authorization model: the types of the app's
objects and the relations users, teams and clients hold on them. The app
writes relations as its data changes ("Ann manages store s1", "order o1
belongs to store s1") and asks Zitadel whether someone may act ("may Ann
refund order o1?"). Zitadel follows the model through teams and parent
objects to answer.

```mermaid
flowchart LR
  ann["user:ann"] -->|member| team["team:support#member"]
  team -->|manager| store["store:s1"]
  store -->|"refunder: [user, client] or manager"| refunder(("refunder on store:s1"))
  order["order:o1"] -->|store| store
  refunder -->|"can_refund: refunder from store"| can(("can_refund on order:o1"))
```

Ann is a member of the support team, the team's members manage store s1,
managers are refunders, and order o1 belongs to s1: so Ann may refund o1.

## 1. Write the model

The model is the `authorization` resource of the login config. Send it with
`applyLoginConfig`; it is live when the call returns. It needs
`authorization.write`.

```json
{
  "set": {
    "authorization": {
      "model": "model\n  schema 1.1\ntype user\ntype client\ntype team\n  relations\n    define member: [user]\ntype store\n  relations\n    define manager: [user, team#member]\n    define refunder: [user, client] or manager\ntype order\n  relations\n    define store: [store]\n    define can_refund: refunder from store\n"
    }
  }
}
```

Rules the server enforces:

- `user`, `team` and `client` are Zitadel's types: the project's users,
  teams and clients. Declare `type user` and `type client` with no
  relations, and `type team` with exactly `define member: [user]`; Zitadel
  answers `member` from the team's memberships, so never write it.
- Every other type is the app's. Object ids are 1 to 255 letters, digits,
  `_`, `.`, `:` or `-`, such as `store:s1` or `order:ord_42`.
- Allowed: direct relations (`[user, team#member, client]`), computed
  relations (`or manager`), union (`or`), tuple-to-userset (`refunder from
  store`) up to 4 hops, and `team#member` as the only userset.
- Refused with `azm.invalid`: intersection (`and`), exclusion (`but not`),
  conditions (`with`), wildcards (`user:*`), other usersets (`group#member`),
  recursion, and more than 4 hops. Each refusal in
  `details.resources[].details.details.refusals[]` names its `code`,
  `line` and `column` in the model: fix that line and apply again.
- Removing a type or relation that stored relations still use is refused
  with `409 azm.in_use`, whose `details.in_use` counts them per type and
  relation. Delete those relations first (step 2), then apply.
- `undoLoginConfig` restores the model before the change.
- `getAuthorizationModel` reads the live model and the login config version
  that pins it.

## 2. Write relations

`writeRelations` (`POST /relations?project_id=...`) writes and deletes up
to 100 relations in one transaction:

```json
{
  "writes": [
    {"object": "store:s1", "relation": "manager", "subject": "team:team_01H...#member"},
    {"object": "order:o1", "relation": "store", "subject": "store:s1"},
    {"object": "store:s2", "relation": "refunder", "subject": "user:user_01H..."},
    {"object": "store:s1", "relation": "refunder", "subject": "client:shop-agent"}
  ],
  "deletes": []
}
```

- A subject is `user:<user id>`, `client:<client id>`, an object of the
  app's types, or `team:<team id>#member`.
- Write only what the model allows: the object's type declares the relation
  and the relation takes the subject's type. Anything else refuses the whole
  call with `400 rln.invalid`; `details.details.index` counts over `writes`
  then `deletes`, and `details.details.reason` says what is wrong.
- Writing a relation that exists, or deleting one that does not, succeeds
  and changes nothing. A delete needs no model, so you can clean up what an
  older model allowed.
- Each relation written or deleted is an `authz.relation.written` or
  `authz.relation.deleted` event; a model change is `authz.model.updated`.
- `queryRelations` (`POST /relations/query`) lists stored relations by
  `object`, `relation` and `subject` (each a full `type:id` or a bare type),
  paged with `limit` and `page_token`.

## 3. Check

The app's backend asks `checkRelation` (`POST /relations/check`) with HTTP
Basic as a confidential client of the project:

```json
{"project_id": "proj_01H...", "subject": "user:user_01H...", "relation": "can_refund", "object": "order:o1"}
```

answers `{"allowed": true}`. Instead of `subject` and `project_id` it may
send the caller's access `token`: the subject is the token's user, or its
client when the client acts as itself. A token where someone acts for the
user (`act`) must hold a scope of an API the calling client serves, and the
answer is the user's relation.

- A check records nothing and writes no event; an app may check often.
- A relation or type the model does not declare is `400 rln.invalid`; a
  check that reads more than 256 times is `400 rln.too_complex`: follow
  fewer objects per `from` step.
- Without a model every relation call answers `409 rln.no_model`.
- Permissions are checked when they are used, never copied into tokens.

## 4. Check in a decision

An API's action rules (see the zitadel-login-config skill, decisions) can
call `allowed(relation, object)`: true when the caller holds `relation` on
`object`. The caller is the user the token acts for, or the client when it
acts as itself. Build the object from `resource` or `context`:

```json
{"name": "manager", "when": "allowed(\"can_refund\", \"order:\" + context.order_id) && context.amount <= 500", "decide": "allow"}
```

- The API makes its one `requestDecision` call; no second call.
- The decision's event (`authz.decision.*`) lists `relations`: each check
  once, with `relation`, `object`, `subject` and `allowed`.
- A check that cannot be answered fails the call with `400 dec.invalid`
  and records nothing, never false: no model, a relation or type the model
  does not declare, a malformed object, or more than 8 different checks in
  one decision. `!allowed(...)` never matches by mistake.
- A rule that reads `resource` refuses a call that sends none.

## Choosing relations

- Give each action the app guards one relation (`can_refund`, `can_view`)
  and build it from roles (`manager`, `refunder`) with `or` and `from`, so
  the app checks one name and the model decides who holds it.
- Grant a whole team with `team:<id>#member`; adding someone to the team
  grants them everything the team holds.
- Point children to parents (`order#store@store:s1`) rather than copying
  grants onto each child.
