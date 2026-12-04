# Flow Engine

> **Status:** Draft
> **See also:** [Overview](README.md) · [Step Response Shape](flow-engine-nodes.md) · [Storage](flow-engine-storage.md)
>
> **Canonical OpenAPI spec:** [`api/openapi/openapi-spec.yaml`](../../../apps/api/api/openapi/openapi-spec.yaml) — endpoints under `/flows`. Schemas in [`api/openapi/components/flows/`](../../../apps/api/api/openapi/components/flows/).

The flow engine is a **server-side state machine** that produces **Capability payloads** (semantic descriptions of fields, actions, and gates) alongside a **LiquidJS template** for rendering. It does **not** hold authentication primitives; those live in [`auth_attempts`](../api/authn-and-auth-flows.md). A flow step that says "collect password" internally invokes the auth_attempt **Go service layer** (never via HTTP), but the `/flows/{flow_id}` handle remains the flow engine's session-scoped UI handle rather than an alias for `auth_attempt_id`.

It is used by web/frontend clients that want a ready-made login and registration experience. Clients that want full control skip the flow engine entirely and drive the auth_attempt primitives (and the Session API) directly.

## Endpoints

```
POST   /flows              Start a flow (creates a session internally)
GET    /flows/{flow_id}          Get current step (re-render)
POST   /flows/{flow_id}/submit   Submit step data, advance state machine
```

The `{id}` is a flow handle returned by `POST /flows` or the latest `POST /flows/{flow_id}/submit`. It may change between responses on pivot or pop — the frontend must always use the `id` from the latest response. The underlying `session_id` remains stable across stacked flows. Flow state itself is stored in an encrypted cookie — see [Storage](flow-engine-storage.md).

## Starting a Flow

```http
POST /flows
{
  "project_id": "proj_01hexample",
  "purpose": "login",
  "auth_request_id": "oidc-123",
  "redirect_uri": "https://app.com/callback",
  "hint": {
    "login_name": "alice@acme.com",
    "team_id": "team_acme"
  }
}
```

| Field | Purpose |
|---|---|
| `project_id` | Required — which project's flow definitions to resolve against |
| `purpose` | What the flow achieves: `login`, `register`, `recovery`, `profiling`, `reauth`, `link_account` |
| `auth_request_id` | The OAuth authorization request the flow answers, admitted only from the browser it is bound to ([ADR 081 §8](../../adrs/081-customer-hosted-login-and-oidc-provider.md)); its `prompt=create` starts at registration, its `login_hint` replaces `hint.login_name`, its application replaces `hint.app_id`, and every response names its client in `client` |
| `redirect_uri` | Where to send the user on completion (from the auth request or explicit) |
| `hint.login_name` | Pre-fills the identifier field, never submitted for the user |
| `hint.team_id` | Scopes flow resolution to a team |
| `hint.user_schema_id` | Scopes to a specific user type |
| `hint.app_id` | Scopes to a specific application |

### Flow Resolution

The server resolves which flow definition to use:

1. Filter the definitions the release pins whose `purposes` map has an entry for the requested purpose.
2. If `hint.user_schema_id` is set, discard definitions for other schemas.
3. Score the remaining definitions: matching app > matching team > project-wide > a definition scoped to a different app or team.
4. Pick the highest score; ties go to the newest `created_at`, then the highest ID.
5. Enter at the step named by `purposes[<purpose>]` in the matched definition.

Project creation provisions the shipped default definition as a normal stored
definition. `POST /flows` does not synthesize an in-memory fallback when no
definition matches; resolution returns `flow_definition.not_found`.

## Flow Definitions

A flow definition is a directed graph of steps, managed as an API resource. Each definition references a **user schema** via `user_schema` — step fields are property names from that schema, and the engine resolves field metadata (type, validation, implicit outcomes) from schema annotations at runtime.

```
POST   /flow_definitions             Publish a new revision
GET    /flow_definitions             List, newest first; `name=` narrows to one flow's revisions
GET    /flow_definitions/{flow_definition_id}        Get one revision

# planned (not in the shipped spec):
POST   /flow_definitions/{flow_definition_id}/validate    Check for dead ends, missing transitions
POST   /flow_definitions/{flow_definition_id}/simulate    Dry-run with mock input
```

A definition is an immutable revision: every `POST` assigns a new id, and a
repeated `name` is a new revision of that flow, not a conflict. There is no
update or delete. Resolution by `name` picks the revision of that name the
release pins. Audience resolution (steps 1-4 above) ranks every definition the
release pins regardless of name, so a new revision of an unscoped flow becomes
the project default the same way a new flow does.

## Schema-Driven Steps

Steps do not have a `type`. Instead, the engine derives behavior from the step's properties:

- **`fields`** — array of user-schema property names or reserved authentication-method fields such as `x-auth-methods#password`. The engine resolves each field's type, validation, and implicit outcomes from the user schema. For example, a property with a non-empty `x-unique` scope is an identifier and implies a `user_not_found` outcome in transitions.
- **`on_success`** — server-side mutation to run after the step's fields validate (`"create_user"` is the only shipped value). Executes before the transition fires.
- **`complete`** — marks the step as terminal (`"redirect"` or `"show"`).
- **`gates`** — definition-schema contract for keyed security challenges such as `{ "captcha": { "kind": "captcha", "provider": … } }`. This is not runtime-supported today: the engine emits an empty `gates` object and rejects `gate_proofs`. Passkey is not a gate — authenticator ceremonies run as credential auth_attempts.

### Planned Post-Submit Policy Evaluation

The design calls for an assurance-policy check after each submission, including
comparison of the session's factors with the requested ACR and dynamic
injection of additional-factor steps. That evaluator is not shipped. Today the
engine stores `RequestedACR` but follows the authored transition graph directly;
reaching a `complete` step is not an ACR decision.

## Flow Completion

A step with `complete` set is the terminal state. The frontend knows the flow is done because `step.complete` is present.

```json
{
  "id": "flow_xyz",
  "session_id": "sess_xyz",
  "step": {
    "name": "done",
    "complete": "redirect"
  },
  "redirect_uri": "https://app.com/callback?code=auth_xyz&state=abc"
}
```

| `complete` | Meaning | When |
|---|---|---|
| `redirect` | Frontend should navigate to `redirect_uri` immediately | Login/reauth with OIDC auth request |
| `show` | Display as a success screen | Registration without auth request, recovery |

`session_token` is reserved in the OpenAPI schema and is not emitted today.
The sealed `_zflow` cookie carries the flow state and rotates on each
non-terminal response.

### What triggers completion

| Purpose | Completion condition |
|---|---|
| `login` / `reauth` | The authored transition reaches a terminal step after the definition's configured checks |
| `register` | `on_success: "create_user"` creates the user, then the authored transition reaches a terminal step |
| `recovery` | Not shipped; `reset_credential` is not an accepted `on_success` value |
| `profiling` | The authored transition reaches a terminal step; required-profile completeness is not evaluated automatically |

## Flow Pivot (Cross-Flow Navigation)

Users navigate between flows (login ↔ register ↔ recovery) without losing context. The session persists.

Transitions with `"action": "pivot"` push a new flow onto the stack. Transitions with `"action": "switch"` replace the current flow entirely.

> **Direction — not runtime-supported.** The definition schema accepts
> `switch`/`pivot` transitions and the validator admits them, but today's
> engine rejects every transition carrying a non-null `action` with
> `{ "code": "flow.unsupported" }` (`internal/domain/flow_state_machine.go`;
> tracked as stubbed in [capabilities.md](capabilities.md)). The shipped
> default flow moves between login and register inside a single definition
> using local re-purposing transitions instead
> (`{ "target": "register", "purpose": "register" }` — see
> [`packages/config/defaults/default-login.json`](../../../packages/config/defaults/default-login.json)).

```json
{
  "name": "login",
  "fields": ["email", "x-auth-methods#password"],
  "actions": [
    {"name": "submit", "kind": "submit", "primary": true},
    {"name": "register", "kind": "navigate"},
    {"name": "recover", "kind": "navigate"}
  ],
  "transitions": {
    "submit": { "target": "done" },
    "register": { "target": "default-register", "action": "switch" },
    "recover": { "target": "default-recovery", "action": "pivot" }
  }
}
```

The pop-and-resume behavior is direction only. Today's runtime rejects the
cross-flow transition before entering the child definition.

## Step Response Shape

See [Flow Engine — Step Response Shape](flow-engine-nodes.md) for the decided response structure. Steps emit **ordered capability arrays** for `fields` and `actions` (each entry carries a `name`; see [ADR 021](../../adrs/021-ordered-arrays-for-step-fields-actions-gates.md)) — the LiquidJS template iterates them and may look entries up by name (`where: "name"`). `gates` remains keyed.

## Storage

See [Flow Engine — Storage](flow-engine-storage.md) for the encrypted cookie model, size analysis, and DB I/O breakdown.

---

## End-to-End Examples

### Example 1: Simple Login (email + password)

**Flow Definition:**

```json
{
  "name": "default-login",
  "user_schema": "sch_01hexample",
  "purposes": { "login": "login" },
  "steps": [
    {
      "name": "login",
      "fields": ["email", "x-auth-methods#password"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true},
        {"name": "register", "kind": "navigate"},
        {"name": "recover", "kind": "navigate"}
      ],
      "transitions": {
        "submit": { "target": "done" },
        "register": { "target": "default-register", "action": "switch" },
        "recover": { "target": "default-recovery", "action": "pivot" }
      }
    },
    { "name": "done", "complete": "redirect" }
  ]
}
```

**Frontend interaction:**

```http
POST /flows
{ "project_id": "proj_01hexample", "purpose": "login", "auth_request_id": "oidc-123", "redirect_uri": "https://app.com/cb" }
```
```json
← 201
{
  "id": "flow_1",
  "session_id": "sess_1",
  "step": {
    "name": "login",
    "fields": [
      {"name": "email", "type": "email", "text_key": "login.field.email", "required": true},
      {"name": "x-auth-methods#password", "type": "password", "text_key": "login.field.password", "required": true}
    ],
    "actions": [
      {"name": "submit", "kind": "submit", "text_key": "login.action.submit", "primary": true},
      {"name": "register", "kind": "navigate", "text_key": "login.action.register"},
      {"name": "recover", "kind": "navigate", "text_key": "login.action.recover"}
    ],
    "gates": {}
  }
}
```

```http
POST /flows/flow_1/submit
{ "action": "submit", "fields": { "email": "alice@acme.com", "x-auth-methods#password": "correct-horse" } }
```
```json
← 200  (password verified; the submit transition reaches `done`)
{
  "id": "flow_1",
  "session_id": "sess_1",
  "step": {
    "name": "done",
    "complete": "redirect"
  },
  "redirect_uri": "https://app.com/cb?code=authz_xyz&state=abc"
}
```

Frontend navigates to `redirect_uri`. Done.

Dynamic factor injection and requested-ACR evaluation are planned; this
definition reaches `done` after password verification because its transition
says to do so.

---

### Example 2: Registration → Auto-Login

**Flow Definition:**

```json
{
  "name": "default-register",
  "user_schema": "sch_01hexample",
  "purposes": { "register": "profile" },
  "steps": [
    {
      "name": "profile",
      "fields": ["email", "given_name", "family_name"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true},
        {"name": "login", "kind": "navigate"}
      ],
      "transitions": {
        "submit": { "target": "set-password" },
        "login": { "target": "default-login", "action": "switch" }
      }
    },
    {
      "name": "set-password",
      "fields": ["x-auth-methods#password"],
      "on_success": "create_user",
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "done" }
      }
    },
    { "name": "done", "complete": "show" }
  ]
}
```

**Frontend interaction (started from login via switch):**

User was on the login flow, clicked "Create account" — a `switch` transition
(direction-only today; see [Flow Pivot](#flow-pivot-cross-flow-navigation)):

```http
POST /flows/flow_1/submit
{ "action": "register" }
```
```json
← 200  (switched to registration flow, email carried over)
{
  "id": "flow_1",
  "session_id": "sess_1",
  "step": {
    "name": "profile",
    "fields": [
      {"name": "email", "type": "email", "text_key": "profile.field.email", "required": true, "value": "alice@acme.com"},
      {"name": "given_name", "type": "text", "text_key": "profile.field.given_name", "required": true},
      {"name": "family_name", "type": "text", "text_key": "profile.field.family_name", "required": true}
    ],
    "actions": [
      {"name": "submit", "kind": "submit", "text_key": "profile.action.submit", "primary": true},
      {"name": "login", "kind": "navigate", "text_key": "profile.action.login"}
    ],
    "gates": {}
  }
}
```

```http
POST /flows/flow_1/submit
{ "action": "submit", "fields": { "email": "alice@acme.com", "given_name": "Alice", "family_name": "Smith" } }
```
```json
← 200
{
  "id": "flow_1",
  "session_id": "sess_1",
  "step": {
    "name": "set-password",
    "fields": [
      {"name": "x-auth-methods#password", "type": "password", "text_key": "set-password.field.password", "required": true, "validation": { "min_length": 8 }}
    ],
    "actions": [
      {"name": "submit", "kind": "submit", "text_key": "set-password.action.submit", "primary": true}
    ],
    "gates": {}
  }
}
```

```http
POST /flows/flow_1/submit
{ "action": "submit", "fields": { "x-auth-methods#password": "strong-pass-123!" } }
```
```json
← 200  (create_user action runs → done)
{
  "id": "flow_1",
  "session_id": "sess_1",
  "step": {
    "name": "done",
    "complete": "show"
  }
}
```

Automatic pop back to a parent flow and requested-ACR evaluation are planned,
not runtime-supported. This standalone registration example ends at `show`.

---

### Example 3: Combined Login + Registration (Single Flow)

A single flow that handles both login and registration using implicit outcomes from schema annotations.

**Flow Definition:**

```json
{
  "name": "combined-auth",
  "user_schema": "sch_01hexample",
  "purposes": { "login": "identify", "register": "profile" },
  "steps": [
    {
      "name": "identify",
      "fields": ["email"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "signin" },
        "user_not_found": { "target": "profile" }
      }
    },
    {
      "name": "signin",
      "fields": ["x-auth-methods#password"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true},
        {"name": "recover", "kind": "navigate"}
      ],
      "transitions": {
        "submit": { "target": "done" },
        "recover": { "target": "default-recovery", "action": "pivot" }
      }
    },
    {
      "name": "profile",
      "fields": ["email", "given_name", "family_name"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "set-password" },
        "user_already_exists": { "target": "signin" }
      }
    },
    {
      "name": "set-password",
      "fields": ["x-auth-methods#password"],
      "on_success": "create_user",
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "done" }
      }
    },
    { "name": "done", "complete": "redirect" }
  ]
}
```

The `email` field has `x-unique: "project"` in the user schema, which makes it
an identifier. Login routes a missing user through `user_not_found` to
`profile`; registration routes an existing user through
`user_already_exists` to `signin`. Direct registration enters at `profile`.

---

### Example 4: SSO Login (Google)

> **Direction:** the submission and the `sso-redirect` step are implemented
> (#1030, see [capabilities.md](capabilities.md)); the callback route that
> finishes the sign-in is #1032. The definition below validates against the
> shipped schema; the runtime exchange shows both legs.

**Flow Definition:**

```json
{
  "name": "sso-login",
  "user_schema": "sch_01hexample",
  "purposes": { "login": "login" },
  "steps": [
    {
      "name": "login",
      "fields": ["email"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "sso_providers": [
        { "id": "google", "name": "Google", "template": "google" },
        { "id": "entra", "name": "Microsoft", "template": "entraid" }
      ],
      "transitions": {
        "submit": { "target": "signin" },
        "user_not_found": { "target": "login" },
        "sso_authenticated": { "target": "done" }
      }
    },
    {
      "name": "signin",
      "fields": ["x-auth-methods#password"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "done" }
      }
    },
    { "name": "done", "complete": "redirect" }
  ]
}
```

The author never writes a `transitions.sso` — the engine handles the reserved
`sso` action transparently (IdP redirect, code exchange, user resolution) and
fires `sso_authenticated` on this step when the IdP returns.

**Frontend interaction:**

```http
POST /flows
{ "project_id": "proj_01hexample", "purpose": "login", "auth_request_id": "oidc-789" }
```
```json
← 201
{
  "id": "flow_2",
  "session_id": "sess_2",
  "step": {
    "name": "login",
    "fields": [
      {"name": "email", "type": "email", "text_key": "login.field.email", "required": true}
    ],
    "actions": [
      {"name": "submit", "kind": "submit", "text_key": "login.action.submit", "primary": true}
    ],
    "gates": {},
    "sso_providers": [
      { "id": "google", "name": "Google", "template": "google" },
      { "id": "entra", "name": "Microsoft", "template": "entraid" }
    ]
  }
}
```

User clicks "Continue with Google":

```http
POST /flows/flow_2/submit
{ "action": "sso", "sso_provider_id": "google", "return_target": "https://login.example.com/login?flow=flow_2" }
```
```json
← 200  (engine-emitted redirect step — not authored in the definition)
Set-Cookie: _zflow=<encrypted-payload>; Path=/; Max-Age=600; HttpOnly; Secure; SameSite=Strict
Set-Cookie: __Host-_zsso=<binding nonce>; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax
{
  "id": "flow_2",
  "session_id": "sess_2",
  "step": {
    "name": "sso-redirect",
    "texts": { "title_key": "sso.redirect.title" },
    "redirect_url": "https://accounts.google.com/o/oauth2/auth?client_id=...&redirect_uri=https%3A%2F%2Flogin.example.com%2F__nextgen%2Fidp%2Fgoogle%2Fcallback&state=<state>&nonce=<nonce>&code_challenge=...&code_challenge_method=S256"
  }
}
```

The flow state does not change on this response, but `_zflow` is re-sealed
like on every response, so its ten-minute window restarts at the submission.
A second `Set-Cookie` line carries the
browser-binding nonce the callback checks (see
[The Binding Cookie](../idp/3-social-login-flow.md#the-binding-cookie)).
`return_target` is the page hosting the orchestrator, where the flow resumes
after the callback; the orchestrator sets `?flow=<id>` on it so the reload
resumes this flow, and its origin must equal the request origin.

The frontend navigates to `redirect_url` and the IdP callback (#1032) returns
control to the same step:

```http
GET /flows/flow_2
```
```json
← 200  (planned SSO callback fires the authored `sso_authenticated` transition)
{
  "id": "flow_2",
  "session_id": "sess_2",
  "step": {
    "name": "done",
    "complete": "redirect"
  },
  "redirect_uri": "https://app.com/cb?code=authz_sso&state=def"
}
```

---

### Example 5: Planned Registration with Captcha

> **Direction — not runtime-supported.** The definition schema accepts this
> gate, but today's engine does not emit it, does not require it before
> submission, and rejects a submitted `gate_proofs` map with
> `flow.unsupported`. Do not use this definition as a protected registration
> flow until gate enforcement ships.

**Flow Definition:**

```json
{
  "name": "protected-register",
  "user_schema": "sch_01hexample",
  "purposes": { "register": "profile" },
  "steps": [
    {
      "name": "profile",
      "fields": ["email", "given_name", "family_name"],
      "gates": { "captcha": { "kind": "captcha", "provider": "altcha" } },
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "set-password" }
      }
    },
    {
      "name": "set-password",
      "fields": ["x-auth-methods#password"],
      "on_success": "create_user",
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true}
      ],
      "transitions": {
        "submit": { "target": "done" }
      }
    },
    { "name": "done", "complete": "show" }
  ]
}
```

The intended behavior is for `gates.captcha` to require a proof before the
submit transition can run. Gate emission, proof verification, and dynamic
policy injection are not implemented today.

---

### Error Handling

When a submission fails validation or proof verification, the flow does **not** advance. The same step is returned with an `error` field:

```http
POST /flows/flow_1/submit
{ "action": "submit", "fields": { "x-auth-methods#password": "wrong" } }
```
```json
← 400
{
  "id": "flow_1",
  "session_id": "sess_1",
  "step": {
    "name": "signin",
    "error": "error.invalid_credentials",
    "fields": [
      {"name": "x-auth-methods#password", "type": "password", "text_key": "signin.field.password", "required": true}
    ],
    "actions": [
      {"name": "submit", "kind": "submit", "text_key": "signin.action.submit", "primary": true},
      {"name": "recover", "kind": "navigate", "text_key": "signin.action.recover"}
    ],
    "gates": {}
  }
}
```

The sealed `_zflow` cookie rotates to prevent replay. The response body does
not contain a rotating `session_token`. The step stays the same, and the
frontend localizes `error.invalid_credentials` before re-rendering it.
