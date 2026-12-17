# Lockout rules: a brain dump

This is a brain dump, not a decision. It describes a problem with login
configuration, one way to solve it, a working spike on the branch
`spike/login-lockout-rego`, and what is still open. Anyone can pick it up.

## The problem

A deploy can lock existing users out of an app, and nothing stops it.

Here is the simplest example:

1. In January, Sarah signs up with an email and a password.
2. In March, the team edits the login flow. After the password, the flow
   now asks for a passkey. The team also turns on `mfa_enabled`.
3. The deploy passes every check. The JSON is valid, the flow graph is
   valid, and the release validator finds a passkey step.
4. Sarah types her password and the screen asks for a passkey. She has
   none, and the step offers no way to create one.

Sarah cannot sign in, and neither can any user who signed up before March.
Nothing crashed. The configuration is correct on its own, but it is wrong
for the users the project already has. The team learns about it from
support tickets.

## Why the current checks miss it

A flow definition is a state machine: steps, and transitions between them.
Today three things check it:

| Check | Where | What it answers |
| --- | --- | --- |
| JSON schema | CLI and server | Is the document shaped right? |
| Flow validator | `domain/flow_definition_validator.go` | Can every step be reached, and can every step reach an end? |
| MFA rule | `domain/release_validator.go` | Is there at least one passkey step on some path? |

None of them looks at the users. A flow can be perfect as a graph and still
have no path for a person who holds only a password.

Two more checks try to close the gap:

- `apps/cli/src/lib/publish/steps/lockout.ts` has three hand-written rules
  (the identifier changes, a schema loses its flow, a method is turned off).
  It reads at most 1,000 users, it skips policy changes, and it runs only in
  the CLI. A deploy through the API, the console or Terraform skips it.
- `zitadel check` in #4070 starts a local server and clicks through the
  login as fake users. It finds real problems, but it picks one button per
  screen, so it finds a lockout only if it walks into it. It also runs only
  on a developer's machine.

That makes five partial answers to one question: can the people we have
still sign in after this change?

## Approaches

The question is the same for every approach: can the people we have still
sign in after this change? The approaches differ in how they answer it.

### Approach 1: a graph

The first proposal was to use graph theory. A login flow is already a graph.
The steps are the nodes, and the buttons are the edges:

```
identify ──▶ password ──▶ passkey ──▶ done
```

Graph algorithms can then answer questions about the flow as a whole:

- Can every step be reached from the start?
- Can every step reach a finishing step?
- Is there a loop with no way out?

These questions are useful, and the flow validator already answers them
(`domain/flow_definition_validator.go`).

**Why a graph alone is not enough.** A graph describes the flow. It does
not describe the person who walks it. Different people walk the same graph
differently:

```
identify ──▶ password ──[needs a password]──▶ passkey ──[needs a passkey]──▶ done

Tom   (password and passkey)  reaches done
Sarah (password only)         stops at passkey
```

For the graph, there is a path from `identify` to `done`, so the flow passes.
For Sarah, the edge out of `passkey` does not exist, because she holds no
passkey. The lockout is not in the graph. It is in the combination of the
graph and the person.

So the graph needs two more things:

1. A label on each edge: what a person must hold to take it.
2. A persona: what each kind of user holds. The check then removes the edges
   a persona cannot take, and asks whether a path is still left.

A third thing follows from how the engine works. MFA is checked at the end,
not on an edge. So a node must be the step plus what the person has proven
so far, for example `passkey|not yet proven` and `done|proven`.

With these three additions, the graph check becomes the right check. But we
then need somewhere to state the labels, the personas and the rules about
proofs, and a way to ask the question for each persona. That is approach 2.

### Approach 2: declarative rules in Rego

Approach 2 keeps the graph and adds the persona. It states everything as
facts and rules, and lets a rule engine answer the question.

An imperative check says how to find the answer: open the page, press the
primary button, read the next step. This is how `zitadel check` in #4070
works. A declarative check states facts and asks a question:

- The password step needs a password.
- The passkey step needs a passkey.
- Sarah holds a password.
- Question: can Sarah reach a finishing step?

[Open Policy Agent](https://www.openpolicyagent.org/) (OPA) is a CNCF
graduated project. It is written in Go and runs inside our server as a
library. Its language, Rego, is based on Datalog, and it has a built-in
`graph.reachable` function. We write the facts and the rules. OPA does the
search.

We do not use CEL for this. CEL is the language customers write their
policies in (ADR 066), and it cannot follow paths through a graph, by
design. Rego stays internal. Customers never see it. OPA also compiles to
WebAssembly, so the same rules can later run in the CLI and the language
server without a server.

#### How it works

On every deploy, and on a dry run from the editor:

1. **Facts from the configuration.** Go reads the release that is about to
   go live (flows, schemas, policies) and turns it into plain JSON: steps,
   moves, what each move needs, and switches such as `mfa_enabled`.
2. **Facts from the users.** One query groups the project's active users by
   schema and by the credentials they hold. These groups are the personas.
   A million users become a few rows, for example "1,840,000 users with only
   a password".
3. **Rules.** The Rego file holds two kinds of rules. The first kind mirrors
   how the engine behaves. The second kind is the checks.
4. **Answer.** Each persona that cannot reach a finishing step is a finding:
   how many users, what they hold, and where they get stuck.

The rules are written once and ship inside the server binary. Only the
facts change from one deploy to the next.

#### The input

```jsonc
{
  // from .zitadel/policies/authentication.json in the release
  "mfa_enabled": true,

  // from .zitadel/flows/*.json, translated by Go
  "flows": [{
    "name": "default-login",
    "schema": "human-user",
    "entry": "identify",
    "steps": {
      "identify": { "moves": [{ "kind": "submit",  "needs": "nothing", "needs_fields": ["email"], "to": "password" }] },
      "password": { "moves": [{ "kind": "submit",  "needs": "password", "to": "passkey" }] },
      "passkey":  { "moves": [{ "kind": "passkey", "needs": "passkey",  "to": "done" }] },
      "done":     { "complete": true }
    }
  }],

  // from .zitadel/schemas/*.json
  "schemas": { "human-user": { "methods": ["password", "passkey"] } },

  // from a test sign-in with each provider
  "idp_claims": { "google": ["email", "name"] },

  // from the database: the personas
  "user_kinds": [
    { "schema": "human-user", "has": ["password"],            "count": 1840000 },
    { "schema": "human-user", "has": ["password", "passkey"], "count": 150000 }
  ]
}
```

#### The rules

The full file is `apps/api/internal/lockout/lockout.rego`. This is its core:

```rego
# How the engine behaves.

can_press(move, kind) if {
	needs_ok(move, kind)
	every field in object.get(move, "needs_fields", []) {
		not field in object.get(kind, "missing", [])
	}
}

needs_ok(move, _) if move.needs == "nothing"

needs_ok(move, kind) if {
	move.needs in kind.has
	move.needs in input.schemas[kind.schema].methods
}

proves_mfa(move) if move.kind in {"passkey", "passkey_register"}

# A node is a step plus whether MFA is proven so far.
pos(step, done) := sprintf("%s|%v", [step, done])

moves(flow, kind) := {pos(name, done): nexts |
	some name, step in flow.steps
	some done in [true, false]
	nexts := {pos(move.to, mfa_after(done, move)) |
		some move in object.get(step, "moves", [])
		can_press(move, kind)
	}
}

reached(flow, kind) := graph.reachable(moves(flow, kind), {pos(flow.entry, false)})

# The check.

deny contains finding if {
	some kind in input.user_kinds
	not signs_in(kind)
	finding := {"schema": kind.schema, "has": kind.has, "users": kind.count, "stuck_at": stuck_at(kind)}
}
```

For the input above, the answer is:

```
1840000 users of "human-user" holding [password] can no longer sign in; they reach only [identify password passkey]
```

#### What the rules catch

| Change | Caught |
| --- | --- |
| A passkey step with no way to create a passkey (Sarah) | Yes |
| MFA turned on with no passkey path | Yes |
| A method turned off while some users hold only that method | Yes |
| The identifier moved to a field that old users lack | Yes |
| No flow serves a schema that users are on | Yes |
| A provider never sends a field the schema requires | Yes, with the fields captured from a test sign-in |

The first two are new. The last four replace the hand-written rules in
`lockout.ts`.

## The spike

Branch: `spike/login-lockout-rego`. It is a proof of concept, not a finished
change.

- `apps/api/internal/lockout/lockout.rego`: the rules.
- `apps/api/internal/lockout/lockout.go`: `Check(ctx, Input)`. It validates
  the input, compiles the rules once, and runs them.
- `apps/api/internal/lockout/release.go`: `FromRelease`, which turns a
  release into the input.
- `apps/api/internal/service/deployment_lockout.go`: the deploy hook and the
  user count. A primary deploy runs the check. A rollback does not, because
  a rollback is the way out of a lockout.
- `apps/api/internal/api/integration_test/deployment_lockout_test.go`: the
  proof on a real server.
- `apps/api/internal/api/integration_test/lockout_engine_agreement_test.go`:
  the same scenarios run through the rules and as a real login through the
  API. The test fails when the two disagree. On its first run it found that
  the engine refuses a passkey registration until the user proves a
  credential, and the rules now model that.
- `ListUserLoginGroups` (Postgres and SQLite): one statement that groups the
  project's active users by schema, held credentials and a missing
  identifier. The query plan test shows an index seek for every lookup.

The refusal uses `dep.invalid`, an error the deploy endpoint already
declares. The spike changes no API.

### Results

| Deploy | On `main` | With the check |
| --- | --- | --- |
| MFA on, a passkey step with no way to create a passkey, password-only users | Accepted | Refused |
| Passkeys turned off, passkey-only users | Accepted | Refused |
| Flow moved to another schema, its users left with no flow | Accepted | Refused |
| The same passkey step, but it also offers to create a passkey | Accepted | Accepted |
| Only a text key changed | Accepted | Accepted |

The check also found five existing integration tests that deploy over users
no flow can sign in. Their scenarios are lockouts on purpose, so they now
deploy through a test helper that accepts the lockout.

### Cost

The check has two parts, and only one depends on the number of users.

- Rules: the cost depends on the number of flows, steps and kinds of user,
  not on the number of users. A large project (10 flows of 30 steps, 70
  kinds of user) takes about 76 ms (`BenchmarkCheck`).
- User count: one grouped statement with `EXISTS` lookups into the
  credential tables, each an index seek. It still reads every active user
  of the project once. The production plan is a credentials bitmask on the
  user row (password 1, passkey 2, SSO 4), updated on every credential
  write, so the count is one indexed `GROUP BY` over one table: roughly a
  few hundred ms for a million users. This number is an estimate, not a
  measurement.

## What stays

- JSON schema validation stays as it is. It checks shape.
- The flow validator stays until the rules cover what it checks.
- The real-login idea from #4070 stays as a small CI test. It proves that
  the rules and the engine still agree.

## How each risk is closed

Each risk below has a closing mechanism. "Done" means the spike has it and a
test proves it.

| Risk | How it is closed | Status |
| --- | --- | --- |
| Missing or misspelled input passes silently in Rego | `Check` validates the input before Rego runs: every flow has a schema, an entry step and a finishing step, every move goes to a real step, and every credential is one of `password`, `passkey`, `sso`. Bad input is an error, never an empty answer. | Done, `TestCheckRefusesInputItCannotRead` |
| A rule that never fires | Every rule has a test case that makes it fire, and one that makes it pass. | Done, `TestCheck` |
| A register or recovery link hides a broken login | The translator follows only moves that stay in the login purpose. A link to "create an account" is not a way in for an existing user. | Done, `TestFromRelease_DefaultLogin` |
| A schema no flow serves | Users on a schema with no login flow are a finding, not an error. | Done, integration case |
| The rules drift from the engine | The same scenarios run two ways in CI: through the rules, and as a real login against the engine. CI fails when they disagree. It already caught one mismatch. The 36 scenarios in #4070 can extend it. | Done, `TestLockoutRulesAgreeWithEngine` |
| MFA counts factor types (something you know plus something you have; a passkey counts as both only with user verification; SSO counts as neither) | The rules track a proven credential, knowledge and possession along the path. User verification is not stored, so where the schema also allows a password the finding says "signs in only if their passkey verifies the user". | Done, agreement rows for SSO plus passkey with and without user verification |
| Users linked to one SSO connection face a step that offers another | Users are grouped by their connections (`sso:<slug>`), and a step offers a move per provider. | Done, agreement rows for matching and other providers |
| Steps the engine adds at runtime (#3757) | When #3757 lands, the same change adds its steps to the translator, and the shared examples catch a mismatch. | To build with #3757 |
| Team connections change without a deploy (ADR 102) | Call the same `Check` on team-connection writes. ADR 102 is proposed and not built, so there is no write to hook yet. | To build with ADR 102 |
| A lockout that is on purpose, such as retiring passwords | The refusal names the users. An explicit override flag on the deploy accepts it, and the audit log records who did it. | To build |
| The user count is slow on a large project | One grouped statement with indexed lookups replaces reading users in pages. The production version adds a credentials bitmask on the user row. | Partly done, `ListUserLoginGroups` |

A read-through of the engine estimates that, with the factor-type and
per-connection rules now in, and the smaller "To build" rules added, the check decides about 90 to 95% of the lockouts a configuration
can cause. The rest depends on things no check can know before a login, and
the check can only report them as conditional: "N users sign in only if
...".

Three limits of the spike, found in review:

- The sign-up rule (a provider that never sends a required field) is
  written and unit tested, but no deploy feeds it yet. It needs the claims
  each provider sends, captured from a test sign-in into a table.
- Counting the users reads every active user of the project once, inside
  the deploy transaction. Each lookup is an index seek, but the work grows
  with the project. The credentials bitmask makes it one pass over one
  table.
- The check sees the users that exist when it runs. A user who signs up
  while the deploy commits is not counted, because sign-ups do not take the
  deploy lock. That is acceptable for a guard, and the next deploy sees
  them.

These things stay outside the check, on purpose:

- A customer's CEL rule over unknown input, such as "only addresses at
  acme.com can sign up". It only affects new users, and nobody can judge it
  before the input exists.
- Whether a provider's real client ID and callback URL are correct, and
  what it sends on the day. That is the outside world. #2017 checked it,
  and it can come back next to this.
- Whether the user still has their device, and what the device can do.
- Request-time inputs such as `max_age`, `acr_values`, the app or the team.

## Open questions

1. Is the deploy refused, or does it warn and need an override?
2. Do the credential flags live on the user row, or does a query compute
   them each time?
3. Who owns the rules when the engine changes?
4. Do the rules replace `lockout.ts` and the MFA rule in the release
   validator in the same change, or later?
