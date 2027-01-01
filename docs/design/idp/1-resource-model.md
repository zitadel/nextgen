# IdP Resource Model

> **Status:** Planning notes  
> **Area:** 1 of 4 (see [`README.md`](README.md))
>
> **Amended 2026-12-07:** a connection can belong to one Team (a team connection). [ADR 102](../../adrs/102-team-connections.md) holds the decisions, and [Team connections](5-team-connections.md) explains the model. Passages below that describe connections as Project-level only are changed by the stories that implement it.
>
> **Amended 2026-12-24:** stored login flows are retired ([ADR 104 §10](../../adrs/104-sign-in-calls-from-a-browser.md#10-stored-flows-end)). A login offers a provider as soon as its user schema lists the slug, and [ADR 104 §4](../../adrs/104-sign-in-calls-from-a-browser.md#4-the-actions-that-are-missing) says how a sign-in goes there and back. Read a "flow" below as one sign-in or sign-up, and its "step" as what the sign-in calls answer next. The outcomes `sso_authenticated`, `sso_user_not_found` and `user_already_exists` are now an answer that is done, one that asks for what is missing (`collect`), and one with the reason `account_exists`.

An Identity Provider (IdP) connection is a tenant-owned configuration file that
defines how Zitadel interacts with external authentication providers (such as
Google or a company's own OIDC provider). OIDC is the only protocol. This document defines the schema, validation rules, runtime behavior, and
lifecycle of these connection files.

**Note on vocabulary:**  
Commands `plan` and `apply` will be replaced by `deploy/promote/status/pull`
(see [#542](https://github.com/zitadel/nextgen/issues/542),
[#541](https://github.com/zitadel/nextgen/issues/541)).
Read "at plan" as "at validation" and "at apply" as "at deployment".

## IdP Connection Shape

A connection operates similarly to a user schema within the Zitadel GitOps
surface.
`zitadel setup` scaffolds a prefilled file, and the tenant can edit it to
customize the behavior.

### File Structure & Identity
**Location**: One file per connection, stored under `.zitadel/connections/`.

**Identity** (`slug`): The `slug` is the stable identifier referenced by user
schemas and flow steps.

**Schema:** Validated against a Zitadel-published JSON Schema (e.g.,
`connection.json`).

## Key Decisions

| Decision | Why                                                                                                                                                                                                                                                                                                                    |
| --- |------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Files under `.zitadel/connections/` | Maintains consistent GitOps surface area.                                                                                                                                                                                                                                                                              |
| Based on Zitadel-defined JSON Schema | Same pattern as `flow-definition.json`                                                                                                                                                                                                                                                                                 |
| Validation | Schema checks single-file rules; a separate validator handles cross-file rules.                                                                                                                                                                                                                                        |
| Protocol details live in a nested `oidc` block | OIDC is the only protocol. A new protocol adds a block instead of restructuring committed files                                                                                                                                                                                                                       |
| `slug` is the identity | User schemas and flow definitions reference connections by slug, so revisions never invalidate references                                                                                                                                                                                                              |
| `template` names the catalog entry | The field reads as a scaffold-source pointer; behavior comes only from the protocol blocks ([area 4](4-cli-provider-setup.md#catalog-schema)).                                                                                                                                                                         |
| Revisioned on the server | In-flight attempts, rollback, and audit need immutable revisions. The CLI syncer is `mutable: true, revisioned: false`, like the flow syncer (`ResourceSyncer`, `apps/cli/src/lib/sync/types.ts`): the server mints each revision under the stable connection id ([area 4](4-cli-provider-setup.md#preview-and-apply)) |
| `claim_mapping` | Derived based on properties in a tenant-defined user schema                                                                                                                                                                                                                                                            |
| Environment Secrets | The secret values are not configured in the connection file. How the value reaches a deployed engine is an open question; with environments ([#534](https://github.com/zitadel/nextgen/issues/534)) it blocks provider sign-in outside development setup ([Secrets and Environments](#secrets-and-environments))       |
| Vendor Configurations | Vendor differences are treated as data; see [Vendor knowledge is data](#vendor-knowledge-is-data)                                                                                                                                                                                                                      |

## Vendor knowledge is data

zitadel/zitadel implements each vendor as a Go package, and most of that code is
configuration written in Go: issuers, endpoints, forced scopes, claim mappings.
Here that knowledge is data: the area 4 catalog carries it, and a connection
file states it.
The engine implements a protocol, OIDC, not a set of vendors.

Across zitadel/zitadel's vendors only a few things are behaviour rather than
data:
- GitHub fetches `/user/emails` when the profile email is private and retains
  the `primary && verified` address.
- Apple signs its own client secret (an ES256 JWT with a one-hour expiry, so an
  implementation caches and refreshes).
- Apple uses `response_mode=form_post`, which turns the callback into a POST.

None of these is in this release.
An earlier draft added named server-side strategies (a registry of
implementations a connection selects by name, starting with a
`supplementary_fetch` for GitHub's email) together with an `oauth2` protocol
block.
Both were removed: GitHub speaks OAuth 2.0 only, so it is not connectable, and
with no OAuth 2.0 provider nothing needs a strategy.
Removing the block is a breaking change ([Forward Compatibility](#forward-compatibility)):
`oauth2` connections stored by earlier alpha releases are not migrated. The
engine refuses one at sign-in, and the author recreates it as `oidc` or deletes
it.
A provider that needs behaviour beyond the OIDC ceremony returns as an additive
schema change once it is scoped; Apple's signed secret is listed under
[Deferred and Cut Fields](#deferred-and-cut-fields).

## Example

Setup scaffolds one file per selected provider:
[`google.json`](schemas/google.json) is the Google one (OIDC, discovery
supplies the endpoints).
A connection contains `${{ NAME }}` variable references and never includes
secret values. It carries a `claim_mapping` generated from the active user
schema.

Tracking is handled by `state.json` (`ResourceEntry`: `id`, `hash`, `name`,
`status`, `previousId`), with `scaffoldedFrom` proposed as an addition; see
[Open points](#open-points).

## The connection schema

The full draft can be found at [`schemas/idp-connection.json`](schemas/idp-connection.json).

How to read the schema:

- **Root vs. Protocol Blocks:** The root level defines universal requirements:
  identity (`slug`, `protocol`, `template`, `display_name`), resolution
  (`subject_claim`, `claim_mapping`, `verified_claims`), and trust
  (`provisioning.creation`).
  Protocol-specific plumbing is isolated inside a nested block.
- **Protocol Selection:** The `protocol` field dictates the active block.
  Its enum is `["oidc"]`, and `protocol == "oidc"` requires the `oidc` block.
  A new protocol would add an enum value and a block of its own.
- **Precise Error Messages:** The schema uses `if`/`then` conditionals rather
  than `oneOf`.
  While `oneOf` throws generic "all arms failed" errors, `if`/`then` pinpoints
  the exact issue (e.g., `/oidc must have required property 'client_id'`).
- **Scope Enforcement:** In the OIDC block, `scopes` must contain `openid`
  (enforced via `required` and `contains`, as JSON Schema `default` values do
  not inject data).
  Without `openid`, it is not a valid OIDC connection.
- **Subject Claims:** The `subject_claim` field is optional and defaults to
  `sub`, which the spec guarantees; override it where `sub` is pairwise, such
  as Entra's `oid`.
- **Strict Secrets:** Literal secrets cannot be committed.
  Because `client_secret` accepts only a whole-value `${{ NAME }}` reference,
  pasting a raw secret triggers an immediate validation error.
- **Editor and UI Affordances:** The `format: "uri"` rule is just an annotation
  for editor linting (per Draft 2020-12).
  `template` names the catalog entry the file was scaffolded from and keys
  vendor knowledge only (glyphs and button branding, the setup scan/match, and
  catalog claim tables); it carries no protocol behavior.
  The engine copies `display_name` and `template` onto the rendered step's
  provider entry, so the flow definition lists only slugs
  ([area 2](2-auth-method-selection.md#rendering-from-the-connection)).
- **TLS Required:** Every endpoint URL (`issuer` and the endpoints in the
  `oidc` block) carries a `pattern` requiring `https://`, with an exception
  for local development (`http://localhost` and `http://127.0.0.1`).
  OIDC requires TLS on these endpoints, and every one of them handles codes,
  tokens, or key material; `format: "uri"` alone is an annotation and would not
  reject an `http://` URL.
- **PKCE and claim source:** The `oidc` block carries `pkce_enabled` (default
  `true`; set `false` only for a provider whose token endpoint rejects the
  parameters).
  The challenge method is not configurable, the engine always uses `S256`
  ([The `state` Record](3-social-login-flow.md#the-state-record)).
  It also carries `id_token_mapping` (default `false`), which reads claims
  from the `id_token` instead of `userinfo`.
- **Endpoints, all or nothing:** The `oidc` block names no endpoints, and
  discovery from the `issuer` fills them, or it names every one:
  `authorization_endpoint`, `token_endpoint`, `jwks_uri`, and
  `userinfo_endpoint` unless `id_token_mapping` is `true`.
  A block that sets some but not all is refused
  ([Partial Endpoint Block](#validator-rules)).
- **Future-Proof Terminology:** "Claim" is used as a protocol-neutral term for
  any provider assertion (whether OIDC claims or future SAML attributes), ensuring root field names remain stable as new protocols are
  added.

### Provisioning

`creation` determines what the engine does with an unknown subject. zitadel/zitadel
expresses the same thing as two booleans
([`oidc/oidc.go#L41-L60`](https://github.com/zitadel/zitadel/blob/632a5196800c5919e5043d482846ec59d7fad88e/internal/idp/providers/oidc/oidc.go#L41-L60)
`WithCreationAllowed` / `WithAutoCreation`), four states behind two bits.
This design names the states instead.

| `creation` | Legacy bits | Unknown subject                                                                                                                                                                                                                                                                                                                                                                  |
| :--- | :--- |:---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `disabled` | allowed=false, auto=false | The provider signs in existing users only. An unknown subject is an error on the step the user started from; the step re-renders with the error and the user picks another signin method. `sso_user_not_found` is not raised as its target is the collection step, which only applies to providers that may create users ([area 3](3-social-login-flow.md#the-three-outcomes)).  |
| `auto` (default) | allowed=true, auto=true | The user is created automatically when claim mapping resolves all the required user fields. Otherwise the collection step is shown for manual creation, prefilled with the known fields from claim mapping.                                                                                                                                                                      |

In the case of `auto`, the user is not created if a required `x-unique` property arrives as unverified. 
The collection step is shown instead for manual creation ([area 3](3-social-login-flow.md#creation-without-collection-creation-auto)).

Two further states deferred to future work:

- `auto_only` (allowed=false, auto=true) creates the user when claim mapping
  resolves every required property, and fails when it
  does not.
  It never prompts for user input, which is the "trust the provider, no user input" mode of
  zitadel/zitadel#8420.
  When `x-verify` is available, an unverified required `x-unique` property also fails.
- `collect` (allowed=true, auto=false), always the collection step, is not
  planned.
  Wanting the user to stop means wanting a property from them, and a required
  property the provider cannot supply already forces collection under `auto`.
  Editing prefilled verified values only drops their verification.

**A ceiling, not a policy.**
The connection states how far this provider's data is trusted, which varies by
provider.
Whether a given user type may sign up at all is a property of the user type,
owned by authentication method settings
([#898](https://github.com/zitadel/nextgen/issues/898)). #898 states that the
effective rule is the intersection, so that policy can narrow the connection's
value (a Google connection at `auto` serving Customers at `auto` and Employees
at `disabled`) and never widen it.
The connection is the only layer that exists in 851.
Recorded under [Product decisions](README.md#product-decisions).

*Note:* The legacy flags that governed account linking (`is_linking_allowed`,
`auto_linking`) have been removed from this initial release.
See [Linking safety](#linking-safety) for details.

### Deferred and Cut Fields

Several fields have been intentionally excluded from the initial schema based on
a strict rule: **nothing is selectable without a backing implementation**.
When these features are eventually built, they will be reintroduced as additive,
non-breaking changes.

| Deferred Field | Return Condition / Status |
| :--- | :--- |
| `secret_strategy` & `secret_params` | When Apple integration is scoped (required for Apple's signed secret). |
| `response_mode` (`form_post`) | When Apple is scoped (the current 851 callback supports GET only). |
| `dynamic_authorize_parameters` | Once a design exists for sourcing runtime values in the authorize URL. |
| `is_linking_allowed`, `auto_linking` | When the deferred account-linking journey is designed and implemented. |
| `creation: auto_only` | When the engine has the error branch for incomplete claims ([Provisioning](#provisioning)). Additive enum value. |
| `is_auto_update` | When per-property verification state exists |
| `enabled` | **Team connections only** ([ADR 102 §2](../../adrs/102-team-connections.md#2-enabled-switches-a-team-connection-off)). It switches one team connection off. It is not valid on a project connection: an unlisted connection is already inert. A team connection is written through the API and is in no release, so the switch takes effect at once and a rollback does not undo it. For a project connection, imperative runtime disabling remains an open point. |
| `kind`, `audience`, `default_schema` | **Cut completely.** No identified use case or need. |

## Claim Mapping

The `claim_mapping` block translates the tenant's internal property names (keys)
into the external provider's claim names (values):

```jsonc
"claim_mapping": { "email": "email", "givenName": "name", "employeeId": "login" }
```

- **Multi-Schema Support:** A single connection can serve multiple schemas.
  Each schema simply filters the mapping, consuming only the properties it
  defines and safely ignoring the rest.
- **Seeded, then owned:** The CLI seeds the `claim_mapping` block during initial
  scaffolding by intersecting the provider catalog's claim table with the active
  schema's property names (matching strictly by name) to ensure the file never
  starts with unknown targets.
  For any remaining unmapped properties, tenants must manually add rows mapping
  their local property name to the exact claim name found in the provider's
  documentation.
  Once scaffolded, this block is strictly tenant-owned; re-running the setup
  journey will only append new mappings and will never overwrite existing rows.
- **Known Limitation:** If two schemas use the exact same property name but need
  it populated from different provider claims, they cannot share a connection.
  The workaround is to create a second connection with a distinct `slug`.
- **No Annotation Conflicts:** The currently unused `x-claim` annotation on user
  properties names "the claim name for this property, if applicable"
  (`user-property.json`), the outgoing side; it does not conflict with this
  incoming mapping.
- **Validation vs. Runtime Safety:** Unknown-target checks run at plan, against
  every referencing schema; the CLI reads the working tree, and the server
  validates during flow definition creation and update.
  At runtime the flow's pinned schema revision filters the mapping; unmatched
  keys are ignored.
  A connection create or revise triggers no server-side pair check: the CLI
  re-lints every pair on any working-tree change, and for hand-authored API
  writes the runtime filter is the safety net, so their warnings lag until the
  next plan or flow definition write.

The `verified_claims` field is the companion map for verification state,
offering two value forms:

| Value | Meaning | Exists because |
| :--- | :--- | :--- |
| `"email_verified"` | Read this claim. | OIDC providers assert verification in a specific claim. |
| `true` | Trust this provider unconditionally. | Entra-style stated trust requires it. |

All `$`-prefixed values are reserved for future verification sources, so the
schema refuses any string starting with `$`.
A typo in a plain claim name fails silently (claim names are provider-controlled
and unchecked at plan time).
One slip is out of reach of the schema: `"true"` in quotes is a claim name, not
the boolean, so the engine looks for a claim named `true`, finds none, and
evaluates the property as unverified on every attempt.
Any string is a valid claim name, so the schema cannot reject it; the validator
warns on the literal `"true"` and `"false"` instead.

A future source would take a `$`-prefixed form; admitting one relaxes the
schema, so it is a non-breaking change.

## Linking Safety

Epic 851 does not include account linking.
The linking fields are excluded from the schema, and the engine has no linking
path.
This section records the analysis that a future linking implementation must
inherit to avoid security flaws:

- **Email linking requires verified claims:** Auto-linking accounts based on
  unverified emails is an account takeover risk.
  Plain OAuth 2.0 `userinfo` lacks verification semantics, and some OIDC providers allow
  tenant admins to set arbitrary emails (such as the nOAuth attack against
  Entra).
  Therefore, auto-linking by email must strictly require verified-email
  coverage.
- **Linking rules are cross-resource:** Tenants name their own properties, and
  the referencing user schema's annotations decide which property acts as "the
  email".
  The connection does not know that, so a check hardcoded on the literal name
  `email` would break for a tenant who calls their property `emailAddress`.
  The linking rule therefore belongs in the validator and the engine, not in the
  connection schema.
- **Username matching limitations:** Username matching has no verification
  equivalent.
  Subject-based matching is the only strongly secure variant.
- **Subject matching is not schema-aware:** Because a single connection can
  serve multiple schemas, one Google account might legitimately back both a
  "Customers" and an "Employees" user.
  The identity link key (`connection`, `subject`) is schema-agnostic, while user
  records (`users.schema_url`) and flow definitions (`user_schema`) are each
  bound to a single schema.
  Consequently, a subject lookup during a flow could return a user record
  belonging to a different schema than the active one.
  Before identity linking can safely match on a subject, the design must resolve
  whether identity spaces are isolated per schema or shared across the project
  ([area 3](3-social-login-flow.md#open-points)).

The `verified_claims` field is included in the 851 schema so the committed
configuration shape stays stable when future capabilities arrive.
In this release, its only reader is the `x-unique` auto-creation gate
([Provisioning](#provisioning)); the per-property results ride on the resolved
external identity and are not persisted.
Broader property gating and persistent on-user verification state come back with
`x-verify`, as does the deferred `is_auto_update`.

**The `x-verify` Dependency:** Although `x-verify` was temporarily removed from
the dialect in [PR #901](https://github.com/zitadel/nextgen/pull/901) due to
lack of use, this design acts as its first future consumer, so all references
here describe its planned return shape rather than the shipped dialect.
[`user-property.json`](../../../apps/api/api/openapi/endpoints/schemas/user-property.json)
today carries only `x-unique`, `x-claim`, and `x-audit`.
While basic gating at the callback's verification evaluation
([area 3](3-social-login-flow.md#callback-processing)) requires only the
annotation, advanced capabilities such as recording verification at creation,
dropping verification on edits, and enforcing the `is_auto_update` downgrade
guard depend on per-property state tracking that does not yet exist.
Because of this missing infrastructure, `is_auto_update` is explicitly deferred
rather than shipped as a no-op.
When `x-verify` is reintroduced to activate the paired `verified_claims`
validator rules, the `x-verify` definition must tighten from a free-form string to
a strict enum of implemented methods.

## Validator Rules

These are cross-file and state-dependent rules that a single-file JSON schema
cannot express.
They are implemented in two places: the TypeScript CLI validator (which reads
the working tree and CLI state during the validation phase) and the Go server
(which mirrors the rules where it has the inputs; its schema-connection share is
enforced when flows are created or updated, as detailed in the
[validation rules](2-auth-method-selection.md#validation-rules)).
The checks comparing `claim_mapping` and `verified_claims` against schemas are
provisional (see [Open points](#open-points)).

| Rule / Constraint | Severity | Description                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| :--- | :--- |:------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| **Slug Uniqueness** | Error | `slug` must be unique across all `.zitadel/connections/` files.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| **Slug Modification** | Error | Cannot change the `slug` on a state-tracked file. A true rename requires creating a new one (see [Lifecycle](#connection-lifecycle)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| **Identity-Critical Revision** | Error | An identity field changed on a state-tracked connection: `protocol`, `subject_claim`, or `oidc.issuer`. Identity links key on the connection id, so the edit would hand existing accounts to whoever holds the same subjects at the new authority. Like slug, these fields are fixed for the life of a connection; a real change is a new connection (see [Lifecycle](#connection-lifecycle)). The explicit OIDC endpoints are not identity fields: a revision may change them, or switch between naming them all and leaving them to discovery, as long as the block stays all or nothing ([Partial Endpoint Block](#validator-rules)). The `issuer` pins the authority on its own, because the `id_token` must carry it as `iss` and discovery must return it ([area 3](3-social-login-flow.md#callback-processing)), so an endpoint change is a repair, not a change of who answers for a subject. State records a content hash, not field values (`ResourceEntry`, `apps/cli/src/lib/sync/types.ts`), so the CLI can name the changed field only by fetching the stored revision; the server's refusal on revise is the authoritative one.                                                                                                                                                  |
| **File Move** | *Handled* | An orphaned state entry paired with a new file using the same `slug` is treated as a file move. State is rekeyed, and the platform is not touched.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| **Orphaned Mapping Target** | Error | A `claim_mapping` target is unknown to *every* referencing schema (assumes at least one schema references the connection). This typically indicates a typo.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| **Missing Mapping Target** | Warning | A `claim_mapping` target is missing from *some* referencing schemas. This is permitted because a connection can legitimately map a superset of fields.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| **Orphaned Verification Key** | Error | A `verified_claims` key is unknown to *every* referencing schema. A typo here means the claim will silently never verify.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| **Claim Needs Scope** | Warning | A standard OpenID Connect claim is read (by `claim_mapping` or `verified_claims`) without the scope that makes a provider return it (`profile`, `email`, `address`, `phone`), when `oidc.scopes` holds only standard scopes. A scope the standard does not define may bundle claims, so it is not judged. Reported once for each field (`claim_mapping` or `verified_claims`) and each missing scope it reads a claim of. It is a warning for a catalog connection as for a custom one: a provider may return the claim another way (the `claims` request parameter, or its own behaviour). |
| **Claim Type Mismatch** | Warning | A standard claim is mapped into a property whose declared type cannot hold it (a number claim such as `updated_at` into a string, an object claim such as `address` into a string). A property with no declared type, or a claim the standard does not define, is not judged. |
| **Verification Source Not Boolean** | Warning | A `verified_claims` source is a standard claim that is not a boolean, so it can never be `true`. |
| **Claim Name Whitespace** | Error | A claim name in `claim_mapping`, `verified_claims` or `subject_claim` has a space at its start or end, so no provider sends it. |
| **Duplicate Provider** | Error | A schema's `sso.providers` or a step's `sso_providers` lists a slug twice. |
| **Unknown Connection Field** | Error | A connection, its `oidc` block or its `provisioning` block has a field the contract does not define (a misspelt `claim_maping`), which the client would otherwise drop without a word, so `deploy` refuses it. |
| **Unmapped Verification Key** | Error | A `verified_claims` key has no `claim_mapping` entry. `deploy` refuses it. |
| **Unreferenced Typo Guard** | Warning | The connection is not referenced by any schema, and a mapping target or verification key is unknown to *every* schema in the working tree.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| **Missing `x-verify` Method** | Warning | A `verified_claims` key points to a property that lacks an `x-verify` method (verification with nowhere to land). Activates when `x-verify` returns (see the dependency note under [Linking Safety](#linking-safety)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| **Literal `"true"` Source** | Warning | A `verified_claims` source is the quoted string `"true"` or `"false"`. Any string is a valid claim name, so the schema cannot reject it, but the engine would look for a claim by that name, find none, and evaluate the property as unverified on every attempt. The boolean `true` is the trust-the-provider form. |
| **Inert Connection** | Warning | The connection is referenced by zero schemas. No flow can offer it, making it completely inert.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| **Impossible Registration** | Warning | A flow registration step offers this provider, but `creation` is `disabled`. The user will never be able to sign up: an unknown subject is an error on the step, and `sso_user_not_found` is not raised ([Provisioning](#provisioning)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| **Impossible Auto-Creation (Data)** | Warning | `creation` is `auto`, but a referencing schema requires a property that the `claim_mapping` does not target. Every sign-in will stop to collect the missing data.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| **Impossible Auto-Creation (Verification)** | Warning | `creation` is `auto`, but a referencing schema requires an `x-unique` property (851) or an `x-verify` property (when `x-verify` returns) that lacks a `verified_claims` entry. Absent entries evaluate as unverified, so the auto-creation condition can never pass.                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| **Mutable Subject Claim** | Warning | Using a mutable claim like `email`, `login`, `preferred_username`, `username`, or `name` as the `subject_claim` introduces an account-hijacking risk: if the external provider ever reassigns that value to a new person, the new user will silently inherit the original holder's account. To prevent this, the catalog safely defaults to scaffolding immutable identifiers, such as Google's `sub`. Furthermore, because the `subject_claim` is permanently fixed for the lifecycle of the connection, `deploy` warns about a profile claim or an account name (`login`, `username`) as the `subject_claim` until the connection is first deployed, and says nothing after, when it can no longer change.                                                                                      |
| **Missing Variables** | Error / Warning | A `${{ NAME }}` reference has no variable behind it. Interactive journeys and the test command's local env check raise `E_CREDENTIAL_MISSING` as an error (the developer is present to fix it). That check only confirms the variables are set; the live credential probe against the provider is deferred ([README](README.md#scope-for-851)). `plan` and `apply` raise it too, for a connection they are about to write, naming the variable and the file; a connection that is unchanged is not re-checked, so one IdP file cannot force secrets into every CI pipeline that only reads. The authoritative presence check for the rest belongs to release-to-environment time ([ADR 062](../../adrs/062-per-environment-variables-and-secrets.md) §9, [#534](https://github.com/zitadel/nextgen/issues/534)) (see [Upstream Security Pushback](#upstream-security-pushback)). Shipped `assertEnvRefs` hard-fails `plan` for schemas and flows today.                                                                                                                                                                                            |
| **Literal Secret** | Error | A hardcoded `client_secret` is present (returns a friendly error message, though the schema strictly rejects it anyway).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| **Reserved Authorize Parameter** | Error | A `static_authorize_parameters` key names an engine-owned protocol parameter (`client_id`, `redirect_uri`, `response_type`, `scope`, `state`, `nonce`, `code_challenge`, `code_challenge_method`) or one the engine reserves (`response_mode`, `request`, `request_uri`: the callback accepts the query response mode only, and the engine composes the request itself), or a credential (`client_secret`, `client_assertion`). A config override of `state` or `nonce` would silently defeat CSRF and token binding, and a credential here would be committed to source control and appended to the public authorize URL. The schema's `propertyNames` already rejects the keys; this rule restates the failure with a friendly message. |
| **Cleartext Endpoint** | Error | An endpoint URL (`issuer`, `jwks_uri`, `authorization_endpoint`, `token_endpoint`, `userinfo_endpoint`) is not `https://`. The schema `pattern` already rejects it, with a `http://localhost` / `http://127.0.0.1` exception for local development.                                                                                                                                                                                                                                                                                                                                                                                                                               |
| **Partial Endpoint Block** | Error | An `oidc` block sets some endpoints but not all. If none of `authorization_endpoint`, `token_endpoint`, `jwks_uri`, and `userinfo_endpoint` is set, discovery fills them. Otherwise `authorization_endpoint`, `jwks_uri`, and `token_endpoint` are required, plus `userinfo_endpoint` unless `id_token_mapping` is `true`. Setting `userinfo_endpoint` alone under `id_token_mapping` still sets an endpoint and is refused. The CLI checks it at `plan`, so the error surfaces before anything is applied; the server runs the engine's connection parse at create and revise, after the schema, and refuses the document with `400 conn.endpoints_partial`, whose details list the missing endpoints. |

## Immutability and Revisions

Editing a connection publishes a new, immutable revision rather than modifying
it in place.
The previous revision continues to exist.
This design serves three critical purposes:

- **Stable Auth Attempts:** An SSO attempt spans an external redirect.
  Configuration is read when building the authorize URL and again minutes later
  during the code exchange.
  To prevent mid-flight changes, an attempt binds to a specific revision when it
  starts and finishes on that exact same revision.
- **Reliable Rollbacks:** A release inherently pins a specific revision of every
  resource (per ADR 035).
  If connections were mutable, there would be no static state to pin for a
  rollback.
- **Built-in Auditing:** Immutable revisions provide a free audit trail (e.g.,
  tracking exactly who changed a client ID, and when).

*Note:* Rotating a secret does not create a new revision because the
configuration file only stores the reference, not the secret's value. Rotation
is a `PATCH /variables` against the environment holding it.
(Flow definitions become immutable revisions too in
[#530](https://github.com/zitadel/nextgen/issues/530), correlated by name rather than
under an outer id).

## Referencing by Slug

Upstream resources, such as schemas (`x-auth-methods.sso.providers`) and flow
steps (`sso_providers`), always reference connections by their `slug`
(e.g., `google`), never by their revision ID.

- **No cascade:** A new connection revision means a new revision id; references
  by slug also avoid cascading changes to user schemas and flow definitions.
- **Restoring Determinism:** The trade-off of referencing a slug is late binding
  (the name `google` does not explicitly state which revision should run).
  To maintain strict determinism, two exported mechanisms handle resolution:
  1. The auth attempt binds the current revision at the exact moment it starts.
  2. The release bundle securely records which revision each slug resolved to at
     the time of construction.

## Connection Lifecycle

- **Slugs cannot be renamed in place:** Schema and flow references, and the
  release's slug resolution, bind to the name, so the validator refuses the
  edit.
  Create a new connection with the new slug, update the references, and retire
  the old one on its own schedule.
- **Renaming a file is a move:** State is keyed by file path, so a `git mv`
  would look like a delete and a create.
  The planner pairs an orphaned state entry with the new file carrying the same
  slug and rekeys without touching the platform; slugs are unique, so the
  pairing is unambiguous.
  Renaming the file and changing the slug at once is a delete and a create.
- **Deletion:** Open, decided with the CRUD API; it must not break a live flow
  ([Open Points](#open-points)).
- **Identity links key on the connection id:** Users created through a provider
  hold identity links tied directly to the connection's unique ID.
  To guarantee these links survive safe edits and are never inherited by
  unrelated connections, the CRUD API enforces strict mutation rules:
    - **Stable IDs:** A connection has two ids.
      The connection id is minted once at create and is what identity links
      reference.
      Each edit stores a new immutable revision under it with its own revision
      id, which attempts and releases pin.
      The split keeps the link target stable while still letting an attempt or a
      release name the exact configuration it ran against.
      Slug uniqueness and the identity fields belong to the connection, not the
      revision.
    - **Slug Reuse:** If a connection is deleted and its slug is reused, the new
      connection receives a brand new ID, protecting the old links.
      *(Note: Whether a retired slug remains permanently reserved to prevent
      schema and flow references from resolving to the new connection is an open
      question tied to the deletion design).*
    - **Immutable Authority Fields:** Changing *who* answers for a subject
      (e.g., the `issuer` or `subject_claim`) while keeping the same connection
      ID would cause silent account takeover: subject `12345` at a new issuer
      would inherit the account of subject `12345` from the old one.
      Therefore, these fields are fixed for life.
      The validator and server will explicitly refuse such edits as an
      **Identity-Critical Revision**.
      The `issuer` alone names the authority, so the explicit endpoints stay
      editable and a broken discovery document is repaired on the same
      connection.
      The repair names every endpoint, not just the broken one: a block that
      sets some endpoints but not all is a
      [Partial Endpoint Block](#validator-rules), so adding only a `jwks_uri`
      to a discovery-based connection is refused.
    - **Authority Migrations:** A true authority change requires creating a new
      connection with a new ID, and users must sign up again under it.
      Preserving links across an authority change is not included in this
      design.
      For a team connection this does not work in the first iteration: the
      email already has an account, so the new connection gives no link
      ([ADR 102](../../adrs/102-team-connections.md#negative--risks)).

**What a revision may change**: A connection's core identity is defined by its
slug, its authority, and its subject rule.
Everything else forms the mutable revision body.

| Fields | On a state-tracked connection |
| :--- | :--- |
| `slug` | **Fixed.** A rename requires creating a new connection ([Slug Modification](#validator-rules)). |
| `protocol`, `subject_claim`, and the authority `oidc.issuer` | **Fixed.** These define *who* a subject is; altering them requires a new connection ([Identity-Critical Revision](#validator-rules)). |
| `client_id`, `client_secret`, `scopes`, `static_authorize_parameters`, `token_endpoint_auth_method`, `pkce_enabled`, `id_token_mapping`, the explicit endpoints `authorization_endpoint`, `jwks_uri`, `token_endpoint`, and `userinfo_endpoint` (all or none), `claim_mapping`, `verified_claims`, `provisioning`, `display_name`, `template` | **New revision.** Safely mutates the configuration. <br><br>*(Note: Generating a new OAuth app/`client_id` at the same authority safely retains the subjects because Google's `sub` is global to the user account. Providers issuing pairwise subjects, computed per sector, so a new app under a different redirect host gets new subjects, turn this into orphaned links and duplicate users; that is a custom-provider question).* |
## Secrets and Environments

Both halves of a connection's credential are variables
([ADR 062](../../adrs/062-per-environment-variables-and-secrets.md)): the file
carries `"client_secret": "${{ ACME_CLIENT_SECRET }}"` and, where the project
registers a separate OAuth client per environment,
`"client_id": "${{ ACME_CLIENT_ID }}"`. The connection is stored and read back
holding those references — nothing resolves on the write path, and the domain
object carries them too (ADR 062 §9); the engine resolves against the
environment serving the request, at the point of use.

**Not by substituting the whole connection.** There is no single "when needed"
here: `client_id` is wanted at `authorize`, `client_id` and `client_secret` at
`callback`. Resolving the whole document at `authorize` would decrypt a
credential that step never uses and hand it to code with no reason to hold it.
Each step fetches the names it needs from the deployment's frozen set
(ADR 062 §7 and §9, `secretVariable`), which costs the same — one query plus one key lookup — and keeps the cleartext
secret out of anything the `authorize` step carries or logs.

This is the pattern the section below was written to constrain, now decided.
The constraints it set are the reason the decision looks the way it does, so
they are kept rather than deleted:

| Ruled Out Approach | Reason | How ADR 062 avoids it |
| :--- | :--- | :--- |
| **Client-side resolution** (uploading the resolved value in the document) | Every immutable revision would permanently embed the secret. Leaks could never be scrubbed, rollbacks would reactivate revoked secrets, and plan diffs would expose secret material in Git and CI logs. | Substitution happens in the engine when a document is served, never before upload. The revision holds the reference. |
| **Server-side OS resolution** (server reads from its own environment) | This only works for self-hosted setups. In a multi-tenant system, operators would be forced to inject every tenant's secrets into the core engine configuration. | Variables are project data, stored per project and encrypted with that project's own key (ADR 029), not process environment. |

**The surviving pattern, as built:** the configuration file stores the
reference, the value is written separately through `PATCH /variables`, and the
engine joins them at serve time. A secret is rotated by a store write, with no
new config revision, and the value stays outside the release boundary — which
is what lets one release be promoted between environments unchanged (ADR 035).

**Strict Invariant:** Secret resolution must never happen upstream of anything
that is diffed, hashed, committed, or printed. ADR 062 §7 holds it: reads return
ciphertext, and decryption happens only during substitution.

### What ADR 062 settled

- **A secret is referenceable only as the whole value.** `"a8f3c1-${{ TAIL }}"`
  is refused (`var.secret_not_whole_value`), because the literal text around a
  placeholder would be rendered into the resolved credential — a credential
  nobody entered, frozen into an immutable revision. The connection schema
  encodes this in `client_secret`'s pattern.
- **No `client_id_env` twin.** ADR 062 rejected a second field beside every
  referencing field: the schema would double and a value could only be
  referenced where someone anticipated it. `client_id` takes a literal or a
  reference in the one field, which is what the open challenge below asked for.
- **Secrets are write-only over the API.** A read answers `{"secret": true}`,
  never a value. That meets the write-only requirement in the pushback below,
  for the API surface at least.
- **Encryption minimums.** Per-project envelope keys, and decryption resolved by
  the key named in the value's own JWE header, so a stored secret survives the
  first rotation of the project's key (ADR 062 §7, ADR 029).

### Open Challenges

- **Rotation confirmation:** Rotation is a critical emergency path. Because
  change detection hashes the file body, a "rotate-then-apply" action would
  silently skip execution ("no change") during an incident. The secret value
  never appears in the file, so a successful apply and a rotation the engine
  never received look identical.

  ADR 062 narrows this rather than closing it: the rotation is now a `PATCH
  /variables` whose success or failure the caller sees directly, so the write is
  confirmed at the moment it happens. What is still missing is a way to confirm
  after the fact *which* value a serving environment currently holds — a read
  would answer `{"secret": true}` and nothing more.
- **Per-environment values do not fall back.** ADR 062 §4 gives the project and
  each environment separate owners with no inheritance, so a `client_id` that is
  the same everywhere still has to be entered on every environment that serves
  the connection; entering it once on the project does not reach them. Nothing
  keeps those copies in step. Whether the "set it once" case gets an answer is
  open in ADR 062 §10.
- **Presence at deploy time:** a reference nothing was entered for is left
  standing (ADR 062 §2), which is right for the substitution pass and wrong for
  a deploy. Validating a release against a target environment before it goes
  live is open in ADR 062 §10 and belongs with deployments (ADR 035).

### Upstream Security Pushback

These are the constraints raised against the then-deferred secret-store
specification. ADR 062 answers the first and third; the second stays open, and
its own bullet says where it now belongs.

- **Write-only production stores** — *met on the API surface.* A secret reads
  back as `{"secret": true}` and never as a value, so no client credential can
  fetch production secret material. The remaining gap is not the API but the
  resolved document: substitution puts decrypted secrets into a served document
  with nothing marking which values they are (ADR 062 §10). The original
  objection follows.

  The proposed "read-back" store, where
  teammates authenticate and fetch per-environment secrets
  ([`configuration-surface.md`](../platform/configuration-surface.md)), is an
  anti-pattern until its blast radius can be quantified.
  It puts production secret material within reach of a client credential
  without saying what a read is authorized against.
  Production values must be writable by the deployment identity, readable
  exclusively by the engine, and never fetchable by local developer setups.
- **Scoping the presence check** — *still open, and now located.* ADR 062 §2
  leaves an unresolved reference standing rather than failing, so nothing forces
  secrets into an unrelated CI pipeline; §9 puts the strict check at
  release-to-environment time, which is where this asked for it. The original
  objection follows.

  Requiring secret validation before a plan
  runs means one file carrying a secret reference makes every CI pipeline that
  runs `plan` demand secrets, even for unrelated PRs.
  The plan phase should only issue warnings.
  A local presence check is only meaningful where the local environment is the
  engine's, because the CLI uploads the reference and never the value.
  Strict presence checks should be answered at release-to-environment time
  ([#534](https://github.com/zitadel/nextgen/issues/534)).
  Until then, a missing secret is first seen when a sign-in reaches the token
  exchange.
  The validator rules adopt this split: `E_CREDENTIAL_MISSING` is an error
  for a connection `plan` or `apply` is about to write, and a connection that
  has not changed is not re-checked, so a pipeline that only reads need not hold
  the secret.
- **Encryption minimums** — *met.* Stating "encrypted at rest" is insufficient;
  the architecture must guarantee per-tenant envelope keys, engine-only
  decryption, and a strictly write-only external API surface. ADR 062 §7 gives
  all three: the project's own `secret` key under ADR 029 envelope encryption,
  decryption only inside substitution, and an API that never returns a value.

## Forward Compatibility

Connection files are committed to version control and entirely tenant-owned.
Therefore, any schema change that invalidates existing files is treated as a
required migration, not just a standard release.

| Change Type | Breaking? |
| :--- | :--- |
| Adding an optional property, a new enum value, a new protocol block, or relaxing a requirement. | No |
| Adding a required property, tightening a constraint, or adding new requirements to an existing enum value. | **Yes** |

This is why unimplemented values are excluded: a placeholder that gains
requirements later breaks existing files.
The receipt suite checks that a future schema with Apple's fields
(`secret_strategy`, `secret_params`, `response_mode`) validates every file that
passes today.

**Reverse Compatibility:** The reverse direction is intentionally not protected.
An older version of the validator will actively reject a newer file containing
unknown fields.
This is the accepted trade-off required to maintain strict and effective
typo-catching.

## Dependencies

Behaviors this design relies on but does not implement.

| Requirement | Owed By |
| :--- | :--- |
| A stable `slug` is the connection's identity: user schemas and flow definitions reference connections by slug only, never by revision id. | [`2-auth-method-selection.md`](2-auth-method-selection.md) |
| An SSO attempt must bind to a specific connection revision at the exact moment it starts. | [`3-social-login-flow.md`](3-social-login-flow.md) |
| An absent verification claim must be evaluated as unverified (fail closed). | [`3-social-login-flow.md`](3-social-login-flow.md) / Engine |
| Truthiness evaluation must strictly accept only boolean `true` or string `"true"`. | [`3-social-login-flow.md`](3-social-login-flow.md) / Engine |
| `is_auto_update` must never silently overwrite a verified property with an unverified value. | [`3-social-login-flow.md`](3-social-login-flow.md) / Engine |
| Strict linking coverage rules must be enforced when the feature returns. | Deferred account-linking journey |
| Slug-to-revision resolution must be securely recorded during release-bundle construction. | [#545](https://github.com/zitadel/nextgen/issues/545) bundle constructor, under the [#529](https://github.com/zitadel/nextgen/issues/529) releases epic |
| The API resolves a slug through the query endpoint (`POST /projects/{project_id}/connections/query` with a `slug` `equals` filter) and strictly enforces uniqueness on creation. There is no get-by-slug endpoint. | Server CRUD API |
| A unique, revision-stable connection id must be established to safely maintain user identity links. | Server CRUD API + Deletion semantics |
| The identity fields (`protocol`, `subject_claim`, `oidc.issuer`) belong to the connection, not the revision: a revise whose body changes one is refused with `400 conn.field_immutable`. The slug is not compared: it selects the connection, so a body with an existing slug appends a revision and a body with a new slug creates a new connection. The explicit OIDC endpoints stay revisable, all or none (`conn.endpoints_partial`). Hand-authored API writes bypass the CLI check. | Server CRUD API |
| A resolved client-secret value must be obtainable during the token exchange step. | Deferred secret-store spec (production); the development-runtime env join is [#851](https://github.com/zitadel/nextgen/issues/851) execution work (see [Open Points](#open-points)) |
| A presence check for each referenced secret, per environment, at release deployment. | Secret-store design ([#534](https://github.com/zitadel/nextgen/issues/534)), under the [#529](https://github.com/zitadel/nextgen/issues/529) releases epic |
| The server must validate every connection body against `connection.json` at create and revise, before a revision is stored. Client-side validation does not cover hand-authored API writes (ADR 035 keeps direct CRUD first-class), and revisions are immutable, so a stored literal secret could never be scrubbed. | Server CRUD API |
| The Go server must mirror and enforce the error-grade cross-resource validator rules where it has the inputs. | Server validator |

## Open Points

- **`scaffoldedFrom` tracking:** An optional string on `ResourceEntry` recording
  which shipped default generated a file, the merge base for upgrading
  scaffolded defaults later.
  Record it now; it cannot be reconstructed afterwards.
- **The secret lifecycle:** The store, its write surface, the engine join and
  rotation are decided by
  [ADR 062](../../adrs/062-per-environment-variables-and-secrets.md): variables
  per project and environment, `PATCH /variables` to write, substitution at
  serve time, rotation as a store write. This document contributes the
  structural constraints and the security pushback in the section above, which
  is what that decision had to satisfy.

  What remains is the CLI join, and it is a real gap rather than a naming one.
  Credential capture still ends in `.env.local`: the local runtime gets the CLI
  process environment plus two fixed server variables
  ([`internal/binary-launcher.ts`](../../../apps/cli/src/lib/server/local/internal/binary-launcher.ts)) or two fixed
  docker `--env` values
  ([`internal/docker-launcher.ts`](../../../apps/cli/src/lib/server/local/internal/docker-launcher.ts)); nothing
  loads `.env.local`, and `plan` checks references against `process.env` alone,
  so no configured provider can complete a token exchange. ADR 062 is explicit
  that these are **not** operating-system environment variables, so the capture
  step should write the value through `PATCH /variables` against the environment
  being configured, and `plan` should check references against that project
  rather than against the shell. Wiring it is
  [#851](https://github.com/zitadel/nextgen/issues/851) execution work, under
  the same never-upstream invariant; area 4 owns it
  ([Dependencies](4-cli-provider-setup.md#dependencies)) and
  [4-cli-provider-setup.md](4-cli-provider-setup.md) still describes the
  `.env.example` / `.env.local` journey.
- **Imperative runtime disable:** A way to disable an IdP imperatively at
  runtime is still needed (e.g., `zitadel idp disable google --env prod`).
  This mechanism must be per-environment, execute in seconds, and remain immune
  to config rollbacks.
  Because of these requirements, it must be specified as part of the runtime
  surface, not as a configuration field.
  A team connection has its `enabled` field for this: it is written through
  the API, takes effect at once and is in no release
  ([ADR 102 §2](../../adrs/102-team-connections.md#2-enabled-switches-a-team-connection-off)).
  It is not per environment, and it is not checked again at the callback
  (ADR 102 §5). For a project connection: attempts pin a revision at start
  ([Immutability and Revisions](#immutability-and-revisions)), so the disable is
  checked again at callback; otherwise it takes effect only for new attempts.
- **Deletion semantics:** A choice must be made between a "refuse-while-pinned"
  approach (which requires a grace window for in-flight attempts) and a
  "tombstoning" approach.
  Decided with the CRUD API design.
- **Deletion must not break a live flow:** Flows and schemas reference a
  connection by slug, and nothing in the design refuses a delete while a flow
  references the slug, so a live login page could render a button whose attempt
  cannot start.
  Either the delete is refused while a live flow's pinned schema lists the slug
  (needs the cross-resource reader, scoped to live pins, or nothing is ever
  deletable), or the engine hides a provider whose slug no longer resolves when
  it renders the step, and an in-flight attempt ends in error
  ([area 3](3-social-login-flow.md#constraints--edge-cases)).
  Neither the refuse-while-pinned nor the tombstoning model answers this: both
  govern in-flight attempts, not flow references to the slug.
- **Schema-keyed validation:** One connection may serve several user schemas,
  so `claim_mapping` and `verified_claims` may name properties of several
  schemas (the superset model).
  How strictly those keys can be checked is open, because a typo and a key
  meant for another schema look alike to the validator.
  Example: a Google connection serving Customers (`email`, `firstName`) and
  Employees (`email`, `department`) legitimately maps all three, so a key that
  only some referencing schemas define can only warn; a key that none defines
  is an error.
  The CLI sees every referencing schema and applies both rules; the server sees
  none during connection creation, so the error-grade half runs during
  flow-definition writes (as a flow definition is the only document that
  references both a schema revision and a connection slug) and the
  warning-grade half is CLI-only.
  A 1:1 rule (one connection per schema) would allow error-grade checks
  everywhere, but it contradicts the epic and duplicates connection config and
  credentials per schema.
  The validator rules record the superset status quo.
- **Catalog claims schemas:** The provider side of a mapping row is unchecked
  at plan time.
  The validator verifies that a `claim_mapping` key names a schema property,
  but any string passes as the claim-name value, because nothing records which
  claims a provider emits.
  A typo'd value fails silently at runtime.
  The claim is never found, so the property stays unmapped, and a typo'd
  `verified_claims` source evaluates as unverified on every attempt.
  The knowledge to catch this already exists.
  The area 4 catalog carries each vendor's claim table.
  Promoting that knowledge to a small claims schema per catalog entry would let
  the plan warn on a claim name `google` is not known to emit.
  A warning, not an error, because extra scopes can unlock claims the catalog
  does not list.
  Custom providers have no catalog entry and keep today's unchecked behavior.
  It is also the base for any future typed or expression mapping.
  Not 851 work.
- **The CRUD API itself:** Currently, no IdP API exists.
  Building the endpoints, generated client, and handlers represents the largest
  pending work item in this domain.

## Related

- [ADR 007](../../adrs/007-gitops-configuration-surface.md): GitOps
  configuration surface
- [ADR 035](../../adrs/035-configuration-environments.md): releases and
  environments
- [ADR 042](../../adrs/042-scaffolded-file-ownership-and-drift-detection.md):
  scaffolded app-file ownership; extended here by analogy
- [ADR 020](../../adrs/020-credentials-out-of-user-schema.md): `x-auth-methods`
  as policy input
- [`../cli/identity-surface.md`](../cli/identity-surface.md): earlier draft of
  this resource
- [`../platform/configuration-surface.md`](../platform/configuration-surface.md):
  secrets, environments (written before ADR 035; its `push` is ADR 035's
  `deploy`)
- `api/openapi/endpoints/schemas/flow-definition.json`: `SSOProvider`, `Gate`
- `apps/cli/src/lib/sync/`: `ResourceSyncer`, state, sync loop
