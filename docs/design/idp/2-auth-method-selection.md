# Auth-Method Selection

> **Status:** Planning notes  
> **Area:** 2 of 4 (see [`README.md`](README.md))
>
> **Amended 2026-12-07:** a connection can belong to one Team (a team connection). [ADR 102](../../adrs/102-team-connections.md) holds the decisions, and [Team connections](5-team-connections.md) explains the model. Passages below that describe connections as Project-level only are changed by the stories that implement it.
>
> **Amended 2026-12-24:** stored login flows are retired ([ADR 104 §10](../../adrs/104-sign-in-calls-from-a-browser.md#10-stored-flows-end)). A login offers a provider as soon as its user schema lists the slug, and [ADR 104 §4](../../adrs/104-sign-in-calls-from-a-browser.md#4-the-actions-that-are-missing) says how a sign-in goes there and back. So two artifacts have to line up, not three: the user schema and the connection. Everything below about the flow step, its `sso_providers` and the cross-checks with a flow is history.

This document defines how a user schema declares which external identity
providers (like Google or a company's own OIDC provider) its users are permitted to sign in with, and
how that configuration is wired into the login flow.

## The Three-Way Linkage

Enabling a social provider for a user schema isn't a single toggle.
It requires three distinct artifacts to align perfectly:

| Artifact | Carries | Current State |
| :--- | :--- | :--- |
| **User schema** | `x-auth-methods: {password, passkey, magic_link, sso, otp}` | The `sso` slot exists. Currently, every entry is strictly `{enabled}` only, with `additionalProperties: false`. |
| **IdP connection** | The external provider configuration itself. | Outlined in area 1 (no server contract exists yet). |
| **Flow step** | `sso_providers: ["google"]`, a list of connection slugs. The engine fills the rendered step's `name` and `template` from the connection ([Rendering from the connection](#rendering-from-the-connection)). | The meta-schema, the flow definition API and stored revisions take the slug list; every render resolves each slug through the connection service and emits `{id, name, template}`. *Constraint:* Any step carrying these **must** define a `transitions.sso_authenticated` (enforced by the validator). |

Each authentication method surfaces differently within a flow, meaning there is
no uniform rendering mechanism across the board:

```text
password → a field:      fields: ["x-auth-methods#password"]      // "only password is field-shaped today"
passkey  → actions:      actions: ["passkey", "passkey_register"]
sso      → its own slot: sso_providers: [...] + transitions.sso_authenticated
```

## Rendering from the Connection

A step lists connection slugs, at most 20; the step schema enforces the
bound. At render, the engine resolves each slug and emits
`{id, name, template}` from the connection's `display_name` and `template`.
The login UI payload (`GetFlowStep200StepSsoProvidersItem`) is unchanged.

The connection is the only source for a provider's name and branding. The flow
definition holds no copy that could go stale when the connection file is
edited, and the validator only checks that the slug exists.

The definition contract (`sso_providers` in
`api/openapi/components/flows/flow-definition-step.yaml`, and the meta-schema
generated from it) is a slug list. Revisions stored with the earlier
`[{id, name, template}]` shape still load, each object read as its `id`.

The engine resolves the slugs on every render, inside the step builder, so a
start, a submit and a step read all emit the same providers. Each slug is read
at the revision the request's release pins, and a slug it does not pin is an
internal error. A connection without `template` renders `template: ""`
until the wire field becomes optional.

## Principle: Capability vs. Usage

A schema's permission to use a method is kept separate from a flow's use of it:

> **Schema declares capability · flow declares usage · validator enforces
> consistency.**

For example, a password's presence in a flow is **not** automatically derived
from the schema.
The schema grants the capability (`password.enabled: true`), but the flow must
independently declare its usage (`fields: ["x-auth-methods#password"]`).
The `validateFlowDefinition` function then cross-checks the two using
`authMethodEnabled` (which mirrors the Go server's
`xAuthMethodsReader.IsEnabled`).

SSO strictly follows this same pattern.
Rather than injecting `sso_providers` at apply time, the CLI writes the flow
edit into the file, so the committed file shows the changes that will be
deployed.
The CLI owns the regions it scaffolded, among them the `sso_providers` arrays
and the SSO steps.
Adding or removing a provider changes those fields, and the CLI makes that edit
only where their current value still equals what the scaffold produces.
A hand-edited field is never overwritten; the journey reports it instead
([area 4](4-cli-provider-setup.md#post-claim-re-entry)).

## Decision: Providers are Referenced in the User Schema

```jsonc
// Customers schema
"x-auth-methods": {
  "passkey": { "enabled": true },
  "sso":     { "enabled": true, "providers": ["google"] }
}

// Employees schema
"x-auth-methods": {
  "passkey":  { "enabled": true },
  "password": { "enabled": true },
  "sso":      { "enabled": true, "providers": ["corp_idp"] }
}
```

SSO providers are listed explicitly in the user schema, rather than behind a
generic `sso.enabled` toggle or through the connection referencing the schema.

**Why a generic `sso.enabled` toggle was rejected:**
- **Peers of password and passkey:** The epic frames Google and GitHub as
  answers to "how should these users sign in?", a property of the schema.
- **UI Visibility:** Both the post-claim journey and the Console need to display
  exactly which authentication methods a schema supports.
  A generic `sso.enabled` flag would only allow them to render a vague "SSO:
  on".

**Why having the connection list its schemas was rejected:**
- **Avoiding Cascading Revisions:** Schemas do not have stable names; they are
  identified by revision IDs.
  If a connection referenced schemas, every schema edit would force a new
  connection revision, requiring complex `FlowRepin`-style rewrite mechanisms.
  Instead, connections use stable `slug`s specifically so they can be safely
  referenced by revision-named resources (like schemas) without triggering a
  cascade.
- **Lookup Efficiency:** "Which providers does this schema offer?" is asked on
  every UI and post-claim render, and the schema is a document those views
  already hold.
  The reverse question is asked only at plan time, where scanning the working
  tree is fine.

### Provider States

A provider is in one of four states for a user type, set by whether that user
type's schema lists it in `sso.providers` and whether a flow on that schema
offers it in a step.

| State | Customer sees | Validator |
| :--- | :--- | :--- |
| Connection file exists, listed by no schema | Nothing. The credentials are kept; no user type can use the provider. | Inert Connection, warning ([area 1](1-resource-model.md#validator-rules)) |
| Listed in `sso.providers`, offered in no flow | The Console and the post-claim menu show the provider as a method of this user type; no login page offers it. Allowed, not wired yet, the same state `password.enabled: true` without a password field is in today. | Dead capability, warning |
| Listed and offered in a flow step | The button, on that page. | the cross-checks below |
| Removed from `sso.providers`, or `sso.enabled: false` | This user type no longer uses the provider. Every flow that still offers it is an error until its step drops it. | Flow enables SSO, Provider ID validity, errors |

These four states describe a project connection. A team connection is not
listed by a schema, so "Inert Connection" does not apply to it. Its states are
in ADR 102
([§2](../../adrs/102-team-connections.md#2-enabled-switches-a-team-connection-off),
[§4](../../adrs/102-team-connections.md#4-the-team-context-is-hintteam_id-kept-for-the-whole-flow),
[§5](../../adrs/102-team-connections.md#5-a-team-connection-is-not-part-of-a-release)).

A disabled authentication slot must be written exactly as `{"enabled": false}`
and must drop its `providers` array.
If a disabled slot attempts to retain its array, the schema will explicitly
reject it ([below](#providers-and-enabled-must-agree)).

**Preventing the "paused" illusion:**
Retaining the array makes the configuration look like the providers are
temporarily "paused."
However, the validator processes `enabled: false` as a complete removal,
throwing errors on any flow that still references those providers.
Rejecting this shape prevents the configuration file from suggesting a state
that doesn't actually exist.

**Why a true "paused" state was rejected:**
We evaluated treating `enabled: false` as a runtime pause (where flow validation
passes, but the engine simply hides the SSO buttons at render time).
This approach was rejected for two structural reasons:

- **The empty step problem:** Treating `enabled: false` as a runtime "pause"
  (simply hiding the buttons) would allow an SSO-only step to pass pre-apply
  validation and reach the engine with zero user inputs, a state the engine
  cannot currently handle.
  True removal avoids this entirely by failing validation *before* the
  configuration is applied, guaranteeing the engine never encounters an
  unrenderable step.
  For the team connection switch, ADR 102 accepts this state: the engine
  returns the step without a button, and `deploy` warns
  ([§3](../../adrs/102-team-connections.md#3-one-switch-in-the-user-schema-and-one-on-the-sso-step)).
- **Semantic inconsistency:** Currently, `password.enabled: false` strictly
  means *removed*.
  A flow that requests a password field against a disabled password slot fails
  validation.
  Treating SSO as *paused* under the same boolean would either break this
  symmetry or force the password validation rules to be dangerously loosened.

Removing a provider is a two-file edit: the slug is removed from
`sso.providers` in the user schema and from `sso_providers` in the flow
definition steps.
Editing only the schema fails because a flow pins a schema revision.
The schema edit re-pins every flow on it, and a re-pinned flow that still
offers the provider fails validation before apply (extending
`apps/cli/src/lib/sync/flow-validation.ts`).
Editing only the flow leaves the schema advertising a provider that no page
offers, which is a dead capability.

Removing a method existing users depend on is not specific to SSO.
A user whose only credential is the removed method is locked out permanently:
the flow offers only the remaining options, and adding a new credential
requires authenticating first, a proof the user can no longer provide.
The same deadlock occurs when a schema moves from passwords to passkeys.
Email recovery isn't available yet.
Recorded as a product decision in the [README](README.md#product-decisions).

### Schema Location for `providers`

Because `auth-method.json` is referenced (`$ref`) by all five authentication
slots, simply adding `providers` to it would allow nonsensical configurations
like `password.providers`.
To solve this, a new `sso-auth-method.json` schema extends the base
definition.
The main `auth-methods.json` schema then specifically points its `sso` slot to
this new file.
Same split as `user-property.json` / `property-name.json`.

### `providers` and `enabled` Must Agree

When SSO is enabled, the slot has a non-empty `providers` array, or
`team_connections: true`, or both
([ADR 102 §3](../../adrs/102-team-connections.md#3-one-switch-in-the-user-schema-and-one-on-the-sso-step)).

- **Avoiding the "Absent-Means-All" Footgun:** If an omitted array defaulted to
  "allow all," adding a new company SSO connection for one specific schema would
  silently activate it across *every* schema where `sso.enabled: true`.
  This directly violates the rule that simply creating a provider connection
  does not make it universally available.
- **Disabled carries no `providers` array:** A generator that emits all five
  slots as `{"enabled": false}` stays valid.
  A disabled slot that still carries a list is rejected, so `enabled` and the
  list never disagree about whether the user type uses social sign-in
  ([Provider States](#provider-states)).
  A disabled slot does not carry `team_connections` either (ADR 102 §3).

The draft: [`schemas/sso-auth-method.json`](schemas/sso-auth-method.json).

The `enabled` field remains strictly required, matching the behavior of the
other four authentication methods.

- **Migration friendly:** A bare `{"enabled": false}` object is perfectly valid.
  This allows an existing schema to introduce the `sso` slot before it actually
  defines any providers.

## Validation Rules

The validation model strictly follows the established password precedent: the
flow declares usage, and the validator checks that the schema explicitly enables
it (emitting an error like
*`step "…": "password" is not an enabled authentication method`* if it fails).

| Rule / Condition | Status & Impact |
| :--- | :--- |
| **Flow enables SSO** | **Mirrors existing logic:** If a step has `sso_providers`, the schema's `sso.enabled` must be `true`. |
| **Provider ID validity** | **New:** Every `sso_providers[]` entry must exist in the pinned schema's `sso.providers` list. |
| **Cross-resource resolution** | **New:** Every name in `sso.providers` must resolve to a valid connection file under `.zitadel/connections/`. |
| **Callback transition** | **Already enforced:** A step utilizing `sso_providers` must define a `transitions.sso_authenticated`. |
| **Full outcome routing** | **New:** A step with `sso_providers` must properly route `sso_user_not_found` and `user_already_exists`. The engine fires three possible outcomes, and routing only `sso_authenticated` dead-ends the other two. |
| **Empty `claim_mapping` intersection** | **New (Warning):** If an offered provider's `claim_mapping` shares zero properties with the pinned schema, the collection fields are not prefilled, and every sign-up stops at the collection step for manual input. |
| **Empty `verified_claims` intersection** | **New (Warning):** If a provider's `verified_claims` keys share no properties with the pinned schema, every property arrives unverified. Where a required property carries a non-empty `x-unique` scope, the auto-creation gate never passes and sign-up stops at the collection step. |
| **Wildcard `issuer_pattern` conflict** | **Warning:** An environment declaring a wildcard `issuer_pattern` cannot produce the exact redirect URIs providers require (environments are design-only until [#534](https://github.com/zitadel/nextgen/issues/534)). The validator returns a warning, never an error: a release is one artifact promoted through every environment, so a pattern environment must not block it. The engine leaves the provider buttons out at render ([area 3](3-social-login-flow.md#constraints--edge-cases)). |
| **Dead capability** | **Warning:** A schema lists a provider that no flow offers. The Console shows it as a method of this user type, but no login page carries the button. |
| **Collection-step conflict routing** | **New:** A step whose `on_success` is `create_user_with_sso` must route `user_already_exists`. Area 3 fires that outcome at collection-step submission as well as at callback resolution, and requires the conflict transition attached to both steps. |

---

## Open Points

- **Generators around a method set:** `sign-in-preset.ts` is a single-select
  over two presets that drives both the schema and the flow generator, with the
  use case applied as a post-transform.
  The epic needs a multi-select over four methods (passkey pre-selected, Google
  and GitHub flagged as needing setup).
  Recomposing the generators around a method set instead of a preset is the main
  CLI work in this area and is not designed yet.
- **Breaking schema migrations:** Switching to `sso-auth-method.json` is a
  breaking change for one specific schema state: any payload containing
  `sso: {"enabled": true}` without a `providers` array.
  While this was valid under the legacy `auth-method.json`, it fails the new
  conditional validation.
  Existing stored schema revisions are immutable and unaffected, but attempting
  to re-publish or edit an affected schema body will trigger a validation error
  until a non-empty `providers` list is added or the `sso` block is removed.
  Schemas omitting the `sso` entry entirely remain unaffected.
  Disabled slots are unaffected too: `providers` was never accepted under
  `auth-method.json`, so no stored schema carries a disabled slot with a list.

## Dependencies

| Requirement | Owed By |
| :--- | :--- |
| **Pair-level `claim_mapping` intersection:** warn when an offered provider's `claim_mapping` shares zero properties with the pinned schema (the [Validation Rules](#validation-rules) row). | `validate.ts` and the Go server mirror, at flow create and update |
| **Pair-level `verified_claims` intersection:** warn when a provider's `verified_claims` keys share no properties with the pinned schema. | `validate.ts` and the Go server mirror, at flow create and update |
| **Register-step topology:** whether registration shares the entry steps' `sso_providers` or carries its own step. Both shapes pass the validator and run, so the choice is scaffolding, not validation. | [`4-cli-provider-setup.md`](4-cli-provider-setup.md#flow-architecture-decisions) (settled: `sso_providers` on both shared entry steps, the password step and the conflict step) |

The two pairing rows live here because the flow definition is the only document
that references both sides: its `user_schema` pins the schema revision and its
`sso_providers` entries name the connections.
Connection-side checks flag a key unknown to *every* referencing schema; partial
per-pair overlap is legitimate, since a connection may map a superset.
Both rows are provisional pending schema-keyed validation
([area 1](1-resource-model.md#open-points)).
Cross-resource rules are implemented twice, in `validate.ts` and the Go server;
the Go mirror of the new error-grade rules is tracked in area 1's
[Dependencies](1-resource-model.md#dependencies).

## Related

- [`1-resource-model.md`](1-resource-model.md) (area 1)
- [ADR 020](../../adrs/020-credentials-out-of-user-schema.md) (`x-auth-methods`
  as policy input)
- `api/openapi/endpoints/schemas/auth-methods.json`, `auth-method.json`
- `packages/config/src/validation/` (`validateFlowDefinition`,
  `RESERVED_OUTCOMES`, `PURPOSE_FLIP_TARGETS`; internal `authMethodEnabled`,
  `resolveFieldChallenge`, `AUTH_METHOD_PREFIX`)
- `packages/config/defaults/default-login.json` (step shapes)
- `api/openapi/endpoints/schemas/flow-definition.json` (`SSOProvider`)
