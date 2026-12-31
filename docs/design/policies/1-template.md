# Template

One template per policy, defined by Zitadel and shipped with the server
([`internal/policy/templates/`](../../../apps/api/internal/policy/templates/)). A
template has five parts: `operations`, the operations that evaluate the
policy; `config`, the settings an instance may set; `config_rules`, how those
settings relate to each other; `context`, the values the rules receive;
`rules`, the named boolean CEL expressions that must all hold, as far as they
are active, for the operation to proceed.

```json
// password — template
{
  "policy": "password",
  "operations": {
    "auth.factor.password.set": ["min_length", "max_length", "history_depth"]
  },
  "config": {
    "min_length":    { "type": "integer", "minimum": 1, "maximum": 64 },
    "max_length":    { "type": "integer", "minimum": 1, "maximum": 200 },
    "history_depth": { "type": "integer", "minimum": 1, "maximum": 4 }
  },
  "config_rules": [
    { "name": "min_length_not_above_max_length", "expression": "config.min_length <= config.max_length" }
  ],
  "context": {
    "candidate":       { "length": "int" },
    "self_service":    "bool",
    "history_matches": "list<bool>"
  },
  "rules": [
    { "name": "min_length",    "expression": "candidate.length >= config.min_length" },
    { "name": "max_length",    "expression": "candidate.length <= config.max_length" },
    { "name": "history_depth", "expression": "!self_service || !history_matches.slice(0, size(history_matches) < config.history_depth ? size(history_matches) : config.history_depth).exists(m, m)" }
  ]
}
```

## `operations`

One entry per operation that evaluates the policy, with the names of the
rules the operation evaluates
([ADR 066](../../adrs/066-operation-policies.md)). `policy.New()` refuses a
template where a listed name is not a rule, and one with a rule that no
operation lists. The gate of an operation looks up the operation in the
template when the server starts, and the server does not start if the
template does not list it.

In the three templates a rule and the setting it reads have the same name,
so `auth.factor.password.set` enforces `min_length`, `max_length` and
`history_depth`.

Each of the three templates lists one operation with every rule. The engine
does not read the lists when it evaluates yet: an evaluation runs every
active rule of the policy.

## `config`

One entry per setting: its type (`integer`, `boolean`, `string` or `array`)
and, for an integer, `minimum` and `maximum`, for a string, `enum`, the
values it may take, or for an array, `max_items` and `max_length`. There is
nothing else: no default, no recommendation, no marker. A string setting
must list its values: a free-form string has no size the startup cost
estimate could bound a rule by, and each value may be no longer than the
bound the estimate assumes (`Limits.MaxListSize`). The values are
snake_case, like the names, since they reach clients in `constraints`.

An `array` is a list of distinct strings, for what a project names and the
server cannot list in advance, such as hosts. Its strings are free-form, so
the template must bound both the list (`max_items`) and each string
(`max_length`, in bytes), by no more than `Limits.MaxListSize`. An entry is
one token: not empty, no whitespace, no control character. An empty list is
a value: the rule is on and holds for nothing
([ADR 066](../../adrs/066-operation-policies.md#amendment-2026-12-01-a-setting-may-hold-a-list-of-strings)).

- Omitted means off. A setting the instance does not set switches off the
  rule that reads it, and an instance with an empty `config` enforces
  nothing. Zitadel does not choose a value on the project's behalf, neither
  in the server nor in the CLI: setup scaffolds the instance empty and sets a
  value only when the developer gives one.
- Bounds are technical. A bound exists only where the server cannot go
  further: 200 code points is the domain's password cap
  (`domain.MaxPasswordLength`), a minimum of 64 is one that a project can meet
  with every hashing method (bcrypt takes 72 bytes), and 4 passwords, the current one included,
  is what one save can afford to verify. A test ties each bound to its Go
  constant: the bound of `max_length` equals `domain.MaxPasswordLength`, and the
  history bound may not exceed the current password plus the
  `domain.UserPasswordHistoryDepth` kept ones storage returns. Raising a limit later
  widens what an instance may set and breaks none; lowering one would, so a
  test holds every template to the record in
  `internal/policy/testdata/settings_compat.json`, which must equal the
  templates. Settings may be added, bounds widened and config rules dropped;
  a record diff that removes, retypes or narrows a setting, or adds or
  changes a config rule, is the signal that stored instances need a
  migration first.
- What the server enforces regardless of any policy stays in the domain. The
  200 cap is checked by `domain.HashPassword` whether or not a policy exists,
  and the gate checks the 72 bytes of a project that hashes with bcrypt;
  `max_length` only lets a project go lower.

## `config_rules`

Named boolean expressions over `config` alone (the context is not in scope,
so a reference to it fails to compile). They catch combinations a single
setting's bounds cannot express, such as a minimum above the maximum. A config
rule runs when every setting it reads is set, whenever an instance is
bound: on publish, in release validation and when the instance is resolved
for an operation, never per evaluation. A stored instance that fails a new
config rule would therefore fail its operation, so the compatibility test
makes adding or changing one show up as a change to
`internal/policy/testdata/settings_compat.json`, which reviewers treat as a
migration of stored instances. A config rule must read at least one setting.

## `context`

The schema of what the rules receive: derived values computed in Go for this
one evaluation, with the raw input kept out. It is also the CEL type
environment the rules are checked against, so a rule referencing an
undeclared field fails `policy.New()`. The context builder per operation is
described in [Evaluation](2-evaluation.md). Only Zitadel's templates read the
context, so it can change with the server; it is not a public contract.

## `rules`

Each rule is one boolean expression that reads exactly one setting, because
a violation has the value of that setting. `policy.New()` refuses a template
where a rule reads no setting or reads two, and one with a setting no rule
reads, which an instance could set to no effect. A template with a key the
format does not have (a misspelled `config_rules`, a `default`) is refused
too, rather than the key being ignored.

A setting is named after what the project sets, and a rule after what the
server enforces ([ADR 066](../../adrs/066-operation-policies.md)). A setting
that holds a limit and its rule have one name, such as `min_length`. By
convention a boolean setting ends in `_enabled`, and the rule that enforces
it has the name without the ending. A further rule that reads the same
setting has a name of its own. `policy.New()` does not check the convention.
The rule name is the key of a violation in a denial, the key in
`constraints`, and the suffix of the login text key
(`error.x-auth-methods#password_min_length`), and the value is the setting's
value. Rule names are therefore public API: snake_case (checked when the
template is parsed), and never renamed once published; a change in meaning is
a new rule.

Context fields take one of `int`, `bool`, `string`, `list<int>`,
`list<bool>`, `list<string>`. CEL could declare more, but the engine could
not fill them from a request, so a template that uses another type is
refused instead of failing every evaluation.

A rule is active when its setting is set. `history_depth` reads its setting
to take the newest N entries of `history_matches`, so the builder may hand
over every kept password it has and the rule still compares only the last N.
Extra entries are ignored, never counted against the user.

A comprehension variable must not reuse the name of a context field or
`config` (`history_matches.exists(candidate, candidate)` is refused): inside
the comprehension the name would mean the local variable, and the engine
would count an input the rule does not read.

Rules are atomic by construction: an expression must type-check to `bool`,
stays under a length cap, and its statically estimated cost stays under a
limit, all checked by `policy.New()`
([Evaluation](2-evaluation.md#limits)). A rule that needs more than that is
two rules.

## Validating an instance

`policy.Engine.Bind` checks an instance and returns it bound, ready to
evaluate; `policy.Engine.ValidateInstance` runs the same check for publishing
and release validation. Both reject, with every problem reported at once:

- a missing or `null` `config` (only an explicit `{}` switches every rule
  off), or a `kind` other than `policy`;
- a setting the template does not declare;
- a value of the wrong type, or outside the bounds;
- a config rule that does not hold.

## Publishing the catalog

The template is meant to be published read-only (`GET /policies/catalog`, not
built yet), so the console, the CLI and the `constraints` endpoint render
from the same source. Until then the CLI is meant to read the settings from
the operation-typed wire schema, which a test will keep in parity with the
template once the resource PR adds it ([catalog](catalog.md)).
