# Constraints

A login form has to render "at least 12 characters" *before* anyone types,
which means part of the policy has to reach an unauthenticated client.
Alongside `evaluate`, every policy therefore answers a second query,
`constraints`: computed from the instance's settings alone, with no request
context, so it resolves before the user has typed anything.

`policy.Bound.Constraints` returns every active rule keyed by name with the
value of its setting:

```json
{
  "policy": "password",
  "rules": { "min_length": 12, "max_length": 32, "history_depth": 4 }
}
```

With no instance, or an empty `config`, `rules` is empty: nothing is
enforced, so nothing is announced.

A denial's `violations` uses the same shape, an absent key meaning no rule. A client renders the hint before
submit and the error after it from the same keys.

## The invariant

Anything `evaluate` can deny for must be discoverable in `constraints`. A rule
found only by failing is a rule the user cannot satisfy. Keycloak shipped
without this projection and had to retrofit it: password policies were
unreachable from login themes
([keycloak#32553](https://github.com/keycloak/keycloak/issues/32553)).

With a rule list the invariant holds by construction: `constraints` is the
set of active rules, each with its setting, and a rule is active in both
queries under the same condition. Which setting a rule reads is known
statically from its checked expression, so nothing is authored twice.

Every rule today is a requirement the caller fixes by changing the input, so
every rule and its setting are disclosed. A rule that must stay hidden (a
lockout threshold an attacker would budget against) is not a requirement in
that sense; the first one brings a disclosure marker, required on every rule,
and drops out of both `constraints` and the denial detail.

Client-side validation is UX, never enforcement. The server re-checks
everything at the policy gate.

## Delivery through the sign-in calls

A sign-up answers the rules with the action that asks for the password; no
new endpoint:

```json
{ "type": "password", "password_length": { "min": 12, "max": 32 } }
```

`createSignUp` without `attributes` says what the page has to ask for. Its
`password` action carries the project's `min_length`, and `max_length` as the
lower of the policy's value and the domain cap of 64, so a form knows the cap
even when no policy is set. Where the password is verified instead (a
sign-in), the action carries no length rules: a stored password that predates
a stricter policy must still sign in. The bounds come from
`service.PasswordPolicy.PasswordLengthBounds`. What the bounds disclose is in
[ADR 066](../../adrs/066-operation-policies.md#what-a-step-discloses).

## The read endpoint (not built yet)

For a password a person chooses outside a sign-up, such as a self-service
change inside a customer application, the same projection needs a read
endpoint.

```http
GET /policies/password/constraints
```
```json
{
  "policy": "password",
  "release": "rel_01KX3RG8A7F0N9WD3P2E4YM5C1",
  "rules": { "min_length": 12, "max_length": 32, "history_depth": 4 }
}
```

Four properties of that endpoint are load-bearing:

- The path names the projection, not the document.
  `GET /policies/{policy}` would imply the instance itself. Returning
  `constraints` under its own path keeps the two apart, which matters once a
  hidden rule exists.
- It never 404s for a catalogued policy. With no instance it answers with
  empty `rules`. A 404 means the policy is not in the catalogue: a client
  bug, not an unconfigured project.
- It is cacheable on the release. Constraints change only when a release
  is deployed, so the response carries its `release` id and that id is the
  `ETag`.
- It is scoped like any other public read, resolving the project the same
  way the rest of the unauthenticated surface does, and reading from that
  environment's active release.
