# Provider Setup Sub-Journey

> **Status:** Planning notes  
> **Area:** 4 of 4 (see [`README.md`](README.md))
>
> **Amended 2026-12-07:** a connection can belong to one Team (a team connection). [ADR 102](../../adrs/102-team-connections.md) holds the decisions, and [Team connections](5-team-connections.md) explains the model. Passages below that describe connections as Project-level only are changed by the stories that implement it.
>
> **Amended 2026-12-24:** stored login flows are retired ([ADR 104 §10](../../adrs/104-sign-in-calls-from-a-browser.md#10-stored-flows-end)). A login offers a provider as soon as its user schema lists the slug, and [ADR 104 §4](../../adrs/104-sign-in-calls-from-a-browser.md#4-the-actions-that-are-missing) says how a sign-in goes there and back. The CLI writes the connection and the user schema. The changes to `.zitadel/flows/default-login.json` below are history.

This CLI journey turns a selected provider (e.g., "Google") into configuration
files.

## Workflow Phases

1. **Surface Callback URI:** Display the exact redirect URI needed for provider
   console registration.
2. **Capture Credentials:** Collect required authentication credentials (e.g.,
   Client ID and Client Secret).
3. **Scaffold Files:** Generate all required resource definitions.
4. **Preview:** Render a diff preview of planned configuration changes.
5. **Write:** Save changes to the local file system (deployment stays with
   `plan`/`apply`).

## Integration Points

A single journey unit powers two distinct callers:

* **Initial Setup (`zitadel setup`):** Called during method selection (Area 2
  generator integration).
* **Post-claim:** Called from the Sign-in methods journey
  ([Post-Claim Re-entry](#post-claim-re-entry)).

## The Sub-journey

The journey is one more setup prompt.
It only collects input, stored as an `idp` slice beside the rest of setup's
collected state.
Setup's execution phase writes the files, as it does for every other prompt.

### Interactive Prompt Workflow

For each selected provider:

```text
◆ Google sign-in needs an OAuth application.
│ Callback URI (development):
│   http://localhost:3000/__nextgen/idp/google/callback
│ Create the application at https://console.cloud.google.com/apis/credentials
◆ Open the Google console in your browser?  (Y/n)
◆ Client ID:  1234-abc.apps.googleusercontent.com
◆ Client secret (published to the project as GOOGLE_CLIENT_SECRET):  ********
```

1. **Announce:** What the provider requires, the exact callback URI per
   environment, and the console URL from the [catalog](#the-provider-catalog).
2. **Offer the Browser:** Opens the console URL. As in the claim journey, this
   is skipped when the run is non-interactive. (No `--no-open` flag: one was
   declared and read nowhere, and was removed rather than left as dead surface
   in `--help`.)
   The prompt then waits while the developer creates the application at the
   provider.
3. **Reuse or Create:** Decides whether to reuse an existing connection file or
   create a new one ([Create or Reuse](#create-or-reuse)).
4. **Client ID:** Prompts with a text input, checking only that the input is
   non-empty.
   The CLI does not know vendor id formats.
5. **Client Secret:** Prompts using a masked password input (`@clack/prompts`).
   An empty input defers capture: the file carries the variable name regardless,
   so the value can arrive out-of-band (see
   [Credential capture](#credential-capture)).
6. **Summary Row:** Appends an entry to the setup's final summary (skipped under
   `--json`), listing the written files and any pending variable assignments.

> **Note:** The developer creates the OAuth application in the vendor console:
> no vendor offers a creation API, and the CLI carries no vendor code.

### Key Rules

* **Skip vs. Cancel:** Cancel aborts setup.
  The sub-journey also offers "skip for now".
  A skipped provider is dropped from method selection and no files are
  scaffolded for it.
  Setup continues, and the final summary points to the Sign-in methods journey
  for adding the provider later.
* **JSON output (`data.idps`):** under `--json` the journey contributes an
  `idps` entry to the result envelope's command payload
  (`apps/cli/src/cli/core/types.ts`), mirroring the announce step per provider:
  slug, template, the connection's callback URI per environment, excluded environments with the
  declaration kind as reason, console URL, the variable the connection
  references for the secret, and whether that variable is set.
  Exclusions are structured so agents can tell a declaration-level exclusion
  from an unconfigured environment without parsing terminal text.

### Post-Claim Re-entry

After claim, the same sub-journey runs behind the Sign-in methods journey.

* **Reuse is the default mode:** an existing connection for the catalog key is
  reused ([Create or Reuse](#create-or-reuse)); create is the fallback.
* **Schema picker:** with several files under `.zitadel/schemas/`, the journey
  asks which schema the methods apply to.
  The prompt is preselected from the chosen schema's current `x-auth-methods`.
  Selecting a provider for a second schema reuses the same connection instead of
  duplicating it.
  The `claim_mapping` gains the catalog claim-table rows whose key the second
  schema defines ([Catalog Schema](#catalog-schema)).
* **Edits in place:** re-runs touch files the developer may have edited by
  hand.
  The schema and flow generator from method selection
  ([area 2](2-auth-method-selection.md#open-points)) owns specific regions of
  them. In the schema that is `x-auth-methods`; in the flow it is the scaffold
  delta (`sso_providers` arrays, the `register-sso` and `sso-conflict` steps,
  the `user_already_exists` retargets, the conflict step's password field and
  passkey action).
  The generator rewrites an owned region only while it still holds exactly what
  the scaffold produces.
  A hand-edited region is not merged; that region is left untouched and the
  journey points to manual editing.
  Deselecting a provider removes exactly what the scaffold added, under the same
  guard (area 2,
  [Provider States](2-auth-method-selection.md#provider-states)).
* **Working tree, not applied state:** the journey reads and edits the working
  tree; a file whose hash differs from the last-applied record in
  `.zitadel/state.json` is shown as having local changes not yet applied.
  A provider shows as configured when its connection file exists, nothing more;
  only a completed test run says it works.
* **Skip destination:** a provider skipped during setup is added later through
  this journey.

## Custom OpenID Connect Connections

A provider the catalog does not list is not an entry in it.
The developer describes the connection instead, and the same sub-journey
announces, collects credentials, scaffolds and writes it
(`connection add oidc`, and the "another OpenID Connect provider"
option in `zitadel setup`, `--sso custom`).

| Input | Rule |
| :--- | :--- |
| **Slug** | Names the connection; schemas and flows reference it by this. Must match the connection contract (`^[a-z0-9][a-z0-9_-]*$`, 64 characters at most) and must not be a catalog slug such as `google`. |
| **Display name** | Shown on the sign-in button. |
| **Issuer** | The provider's issuer URL, checked against the same pattern the server enforces. Endpoints come from OIDC discovery; none are written. |
| **Scopes** | Space or comma separated; `openid` is required. Defaults to `openid profile email`. |

What is different from a catalog provider:

* **Identified by slug, never by issuer.** A Project may hold several
  connections to one issuer, with different credentials or mappings, so the
  slug is the only thing that says "the same connection". A slug already in use
  is reused when it names a connection to the same issuer (rerunning changes
  nothing) and refused when it names a connection to somewhere else, since
  replacing it would repoint every schema and flow that references it.
* **No vendor knowledge.** No console URL to open, no `template` written (the
  login UI shows a text-only button), and no callback guidance.
  The announce step names the issuer as the place to register the client.
* **Standard claims only.** The connection maps the claims the `profile` and
  `email` scopes define, narrowed to the properties the schema has
  (`email → email`, `givenName → given_name`, `familyName → family_name`), and
  trusts `email` only when the provider returns `email_verified: true`. A provider that never sends `email_verified` therefore never gets a verified email: the person lands on the collection step instead of being created automatically.
  That is the OpenID Connect standard, not Google's behaviour.
  Any other attribute (`contactEmail → mail`) is mapped by editing the file;
  explicit inputs for those mappings and for `verified_claims` come later.
* **Credential variables follow the slug**: `ACME_SSO_CLIENT_ID` and
  `ACME_SSO_CLIENT_SECRET` for `acme-sso`, exactly as for a catalog provider.
* **`setup` takes one custom connection.** The wizard offers the option once;
  further connections are added with `connection add`.

## Callback URIs

The callback URI follows Area 3's exact specification
(`{environment issuer}/__nextgen/idp/{slug}/callback`), an exact-match path
carrying no flow ID, one per connection
([area 3](3-social-login-flow.md#callback-uri)).
Setup and `sso enable` print it in their text output and as `callback_uri` in
their JSON output.
The journey's role is strictly to derive and surface these copyable URIs per
environment.
The development origin is `http://localhost:{port}` from the setup port,
persisted as `ZITADEL_ISSUER` in the environment files `setup` writes.
A later run reads the stored issuer instead of asking for the port again.

### Multi-Environment Evaluation

The journey iterates over all environment definitions declared in
`zitadel.json`, evaluating them by declaration type:

- **Exact Issuers (`issuer`):** one copyable URI per connection and origin:
  a project with two connections registers two URIs per origin.
  The platform schema types `issuer` as a string or an array of exact origins
  ([`configuration-surface.md`, `zitadel.json`](../platform/configuration-surface.md#zitadeljson--the-root));
  with [#534](https://github.com/zitadel/nextgen/issues/534), an array
  contributes one row per origin.
- **Pattern Issuers (`issuer_pattern`):** excluded.
  Providers need exact redirect URIs and a pattern has no enumerable origins.
  The release still deploys there; the engine hides the providers at render
  ([area 3](3-social-login-flow.md#constraints--edge-cases)).

### Default Output Example

```text
development   http://localhost:3000/__nextgen/idp/google/callback
preview       excluded: declared by issuer_pattern, not an exact issuer
```

## The Provider Catalog

Following Area 1's principle that
["vendor knowledge is data"](1-resource-model.md#vendor-knowledge-is-data), the
catalog is bundled in `packages/config`, so scaffolding works offline.
Epic 851 includes one entry: `google`.
GitHub speaks OAuth 2.0 only, and OIDC is the only connection protocol, so
GitHub has no entry ([area 1](1-resource-model.md#vendor-knowledge-is-data)).
[`schemas/catalog.json`](schemas/catalog.json) is an example of the full table.

The values below are the vendor knowledge; how a connection is composed from
them is not. `packages/config/src/idp/` therefore holds one class per provider
over a shared `IdpProvider` interface, rather than a JSON table the callers
interpret: a table would push each vendor's differences into a branch in shared
code. Adding a provider is a class
and a line in the registry.

Not in the table:

- `client_id` is prompted.
- The default slug is the entry's key (`google`).
- The client-secret variable name is derived from the slug (e.g.,
  `GOOGLE_CLIENT_SECRET`); the connection references it as
  `"client_secret": "${{ GOOGLE_CLIENT_SECRET }}"`.
- `provisioning` is a scaffold default rather than vendor knowledge.

The bundled table ages with the installed CLI, so a vendor change reaches new
scaffolds only through a package upgrade.
The risk stops at scaffold time.
The written file is tenant-editable, Google's endpoints resolve through
discovery at runtime, and the server validates every deploy.

### Catalog Schema

| Field | Purpose & Usage |
| :--- | :--- |
| **Protocol Block**<br>*(endpoints/issuer, `static_authorize_parameters`, `token_endpoint_auth_method`, scopes, `verified_claims` defaults)* | Populates the connection file from Area 1's test-verified examples. The prompted `client_id` is filled in; `claim_mapping` is derived from the claim table (next row). |
| **Claim Table**<br>*(schema property name → provider claim name)* | Authored per provider, like the rest of the catalog entry, not derived: each row pairs a schema property name with the provider's documented claim, cross-checked against zitadel/zitadel's provider packages. At scaffold the rows whose key the active schema defines become the connection's `claim_mapping`. |
| **Display Name & `template`** | Written to the connection file as `display_name` and `template`, shown in CLI console output. The engine copies them onto the rendered step ([area 2](2-auth-method-selection.md#rendering-from-the-connection)); the flow definition carries only the slug. |
| **Console URL & Docs URL** | Surfaced during the announce step and within error envelopes. |
| **Callback Guidance**<br>*(multi-URI client vs. app-per-environment)* | Surfaced during the announce step to guide developer app registration. |

### Mapping Defaults

The default slug matches the catalog key.
For the default schema, `email` is mapped; use-case properties (`givenName`,
`familyName`) are added whenever present in both the target schema and the
provider's claim table.
Properties the claim table does not know stay unmapped.
The setup summary names the schema's required properties that got no mapping, so
the tenant can add rows or accept that the collection step asks for them.

## Credential Capture

> **Reconciled with [ADR 062](../../adrs/062-per-environment-variables-and-secrets.md).**
> Both halves of this section now describe one model. The connection file
> carries `${{ NAME }}` references and never a value, and the values themselves
> are project data: captured credentials are published through the variables
> API against the project being configured, and the engine resolves them when
> it serves the connection. Nothing is written to `.env.local` or
> `.env.example`, and no credential reaches the filesystem at all — so the
> gitignore gate the earlier design needed is gone rather than relaxed.

Credentials are per environment; the connection is not.
The connection file carries references.
`client_secret` is always a `${{ NAME }}` reference, and `client_id` becomes
one when it differs per environment
([ADR 062](../../adrs/062-per-environment-variables-and-secrets.md)).
The same revision is promoted to every environment unchanged; each environment
fills the references with its own values.
Vendor policy decides which values differ.
A provider whose client accepts one callback URL needs one app per origin and a
`${{ <SLUG>_CLIENT_ID }}` per environment.
A Google client accepts several redirect URIs, so one literal client id serves
every environment.

In 851 the journey captures one client id and one secret for development, the
only environment that exists ([README](README.md#scope-for-851)).
Adding an environment later means adding values, not editing the connection.
That depends on [#534](https://github.com/zitadel/nextgen/issues/534) defining
environments, the secret store holding per-environment secrets, and the engine
resolving `${{ NAME }}` in the client id.

### Client ID Rules

- **Literal or reference:** `1234-abc.apps.googleusercontent.com` or
  `${{ GOOGLE_CLIENT_ID }}`, from prompt or flag.
  References reach the engine unresolved and are resolved per environment (area
  1's syntax).
- **Flags:** Provider-specific flags (e.g., `--google-client-id`) skip
  the interactive prompts.
- **Stubbing:** Referenced environment variable names are automatically stubbed
  into `.env.example`.

### Client Secret Rules

- **Variable Naming:** Derived automatically from the connection's slug
  (uppercase, non-alphanumerics converted to `_`, suffix `_CLIENT_ID` or
  `_CLIENT_SECRET`, and prefixed with `_` if starting with a digit).
  Examples: `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`.
  Derived from the slug rather than the provider, so a second connection for
  the same provider has credentials of its own; two slugs that would derive one
  name are refused rather than sharing it.
  A reused connection keeps the variable names it already references, whatever
  they are — a hand-edited file may point at `ACME_SECRET`, and publishing to a
  slug-derived name instead would store the value where nothing reads it.
- **What is written where:**
  - The connection file gets `${{ NAME }}` references for **both** credentials.
    The secret because the file is committed and a revision is immutable, so a
    literal could never be scrubbed; the id because each environment registers
    its own application, and a literal would force one connection file per
    environment.
  - Both values are published to the project through the variables API — the
    secret as a secret, the id as an ordinary variable, so it can be read back.
  - Nothing else. No `.env.local`, no `.env.example`, no credential on disk.

#### Safety & Security Gates

* **Nothing on disk:** Neither credential is written to a file, so there is no
  gitignore gate to pass and no local file to leak. ADR 062 §7 applies to the
  secret from the moment it is published: it can be replaced but never read
  back.
* **CLI Safety:** Secret values are never exposed in process arguments (`argv`)
  — no `--client-secret` flag exists, and none will. The secret is prompted for
  on a TTY and read from stdin on a non-interactive run, as `variable set`
  does, so it reaches neither shell history nor a process listing nor a CI log.
* **Required, not deferrable:** Once a provider is chosen the secret is
  mandatory. A connection scaffolded without one produces a sign-in button that
  fails at the token endpoint with `invalid_client`, in a browser, long after
  the command reported success.
* **Rerun Behavior:** A rerun that supplies a credential republishes it, so a
  changed client id takes effect instead of being silently ignored. A rerun
  that supplies nothing publishes nothing and changes nothing.

## Missing Credentials

Missing credentials fall into two distinct execution states:

### Missing Client ID (Capture-Time)
- **Interactive:** The prompt pauses and waits for user input.
- **Non-Interactive:** Fails with `E_VALIDATION` before writing resources when a
  create is required.
  The envelope carries the console URL and callback URI in `hint` and the flag
  to pass in `next_commands`.
  A scan match needs no client id and follows the reuse rule
  ([Create or Reuse](#create-or-reuse)).
- **Environment Reference:** A `${{ NAME }}` reference is what the connection
  file always holds, so a client id is never compared against it; only a
  literal id already in a hand-written connection can disagree with a supplied
  one, and that disagreement stops the command.

### Missing Secret Value
- **A publish that did not land is reported, with the command that fixes it.**
  The result says whether the project received each credential (`stored`,
  `deferred`, `failed`); anything other than `stored` names the
  `variable set <NAME>` command that completes the job, in the
  terminal warning and in `next_commands` — the latter matters because `--json`
  prints no warnings at all.
- **`plan`/`apply` do not check the value.** A connection's `${{ NAME }}` is
  resolved by the engine when it serves the connection, not by the CLI, so an
  unpublished variable is not a validation failure here. It surfaces at the
  provider on first sign-in, which is why the publish is reported at capture
  time rather than left to be discovered later.

## Create or Reuse

The setup sub-journey reuses an existing connection file or creates a new one,
without duplicating connections across re-runs.

### Scan & Match Logic

* **Identity-Based Scan:** Scans `.zitadel/connections/*.json` matching on `template`
  (equal to catalog key) or the protocol block's `issuer` (equal to
  `https://accounts.google.com`).
  Endpoints take precedence if `template` conflicts.
* **Single Hit (Reuse):** Displays slug and `client_id` for interactive
  confirmation.
  A non-interactive run auto-reuses when no client id was supplied; the Missing
  Client ID rule applies to creates only, and reuse writes no new resource.
  It also auto-reuses when the supplied id matches the stored `client_id`.
  A mismatch fails with `E_VALIDATION` naming both ids.
  Extends the connection's `claim_mapping` to the active schema, without
  touching existing secrets.
  Republishes a supplied credential, so a rerun with a changed client id takes
  effect; a rerun supplying nothing publishes nothing.
* **Multiple Hits:** Prompts interactive user selection; throws a
  non-interactive error listing matching candidates.
* **No Hit (Create):** Scaffolds at catalog slug.
  If slug or filename collides with an unmatched connection, prompts for a new
  slug or throws `E_CONFLICT` using atomic file writes (`wx`).
  `--force` does not apply to connection files.
* **Idempotency:** Re-running with unchanged inputs changes nothing: same files,
  same state hashes, no plan changes.

## Scaffolded Artifacts

Selecting `google` on the default scaffold touches the following target files:

| Artifact | Change |
| :--- | :--- |
| **`.zitadel/connections/google.json`** | New connection file containing the captured `client_id`. |
| **`.zitadel/meta/connection.json`** | Local copy of the meta-schema. |
| **`.zitadel/schemas/default-human-user.json`** | Sets `x-auth-methods.sso: { "enabled": true, "providers": ["google"] }`. |
| **`.zitadel/flows/default-login.json`** | The SSO routing delta below. |
| **`.zitadel/state.json`** | Connection state entry. |

### Flow Architecture Decisions

#### 1. Shared Entry for Login and Registration
The shipped default (`packages/config/defaults/default-login.json`) handles
login and registration in one definition.
`sso_providers` goes on both entry steps, which settles area 2's register-step
topology [dependency](2-auth-method-selection.md#dependencies).

The `password` step carries the providers too. Someone who signed up with a
provider has no password, and if they type their email instead of clicking the
button the `identifier` step sends them there: a step with only a password
field is a dead end for them. The step routes what comes back from a provider
like the entry steps do, including `user_already_exists` to `sso-conflict`: the
collision binds to the identified user either way, and the conflict step says
why they are back and offers the other ways in, where the step itself would
show an unchanged form and put itself on the back stack twice. Under
`creation: auto`, when the provider account is someone else's, or unknown, the
engine restarts the flow rather than creating a user; under `creation:
disabled` an unknown account shows `error.sso_creation_disabled` on the step.
The step is edited only when the generator recognises it: the shipped step of
either preset, once the providers and the routes it writes are set aside. A
hand-edited one, including one whose provider routes were pointed elsewhere, is
left alone and reported, as for every other generated step.
A password step that is exactly the shipped one reads as unedited, so a button the
developer removed on purpose comes back on the next `connection add`; nothing in the file
distinguishes that from a project enabled before the step offered providers.
Showing only the providers linked to the identified user, or skipping the step
for a user without a password, would tell anyone who types an email which
sign-in method that account uses, so neither is done.

#### 2. The Three-Outcome Rule for SSO Steps
Every step carrying `sso_providers` must explicitly handle three outcomes:
`sso_authenticated`, `sso_user_not_found`, and `user_already_exists`.
The first two are SSO-only routes; `user_already_exists` is shared with typed
collisions ([decision 5](#5-retargeting-registration-collisions)).
*   **`sso_user_not_found` → `register-sso`** on every step, so an unknown
    user reaches the collection step after one ceremony whether they started
    on the sign-in or the register page. The `password` step carries the route
    only because the rule requires it: the attempt there is already bound to the
    identified user, so under `creation: auto` an unknown provider account restarts the flow instead
    ([area 3](3-social-login-flow.md#resolution-branches)).
    The engine flips `CurrentPurpose` to `register` on the way.
*   **`user_not_found` is untouched.**
    The shipped default already routes it, `identifier.user_not_found →
    register`, and the scaffold keeps that transition as it is.
    The `register` step needs no `user_not_found` route of its own.
    It runs under register purpose, where finding no user is the normal case,
    and a typed submission can only fire `user_already_exists`
    ([`capabilities.md`](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/docs/design/flowengine/capabilities.md#steps--state-machine)).

#### 3. The SSO Collection Step (`register-sso`)
Modeled after `register-password`, this step creates the user from the external
identity.
*   **Fields:** Renders schema fields from the register entry (defaulting to
    `email` plus any active use-case properties).
    The scaffold leaves out credential fields. A password field added by hand
    stores the password with the user
    ([area 3](3-social-login-flow.md#engine-rules-for-prefill--confirmation)).
*   **Execution:** Pre-fills values from mapped IdP claims and enforces
    completion for empty required fields.
    A unique value the provider verified is rendered read-only, and a submit
    that changes it is refused (`error.sso_verified_unique_value_changed`).
    If a user modifies any other pre-filled value, its verification status is
    dropped.
*   **Action:** Executes `on_success: "create_user_with_sso"` upon submission to
    consume the identity.
*   **Collision Routing:** If a submitted value collides with an existing
    user, the engine binds that user and `user_already_exists` routes to
    `sso-conflict`.

#### 4. The Unified Conflict Step (`sso-conflict`)
This is a comprehensive recovery step presented under "account exists"
messaging.
Because the system cannot know which methods the colliding account possesses, it
offers every method the schema enables: the password field, the passkey action,
and the SSO provider buttons.
The engine binds the attempt to the colliding account.
*   **SSO Outcomes:** Carrying `sso_providers` puts the step under the
    three-outcome rule:
    *   `sso_authenticated` routes to `done`: the user signed in with a
        provider already linked to that account.
    *   `user_already_exists` targets `sso-conflict`: the account the provider
        returned is the one already identified, and the conflict step explains
        that and offers the password, passkey and providers.
    *   `sso_user_not_found` routes to `register-sso`: reachable only if the
        provider returns a different, unknown subject (the user switched
        provider accounts mid-loop).
    *   A wrong password re-renders the step with an error and no transition
        ([`capabilities.md`](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/docs/design/flowengine/capabilities.md#steps--state-machine));
        `user_already_exists` comes from identifier resolution.
*   **Navigation Fallback:** Includes a secondary `sign_in` action targeting
    `identifier` (`{ "target": "identifier", "purpose": "login" }`) so the user
    can back out and use a different account.
*   **Transition Logic:** In-definition navigation.
    A tenant with separate login and register definitions uses
    `"action": "switch"` instead (dropping `purpose`).
    `pivot` is not used, as it would return the authenticated user to the
    conflict step
    ([area 3](3-social-login-flow.md#navigation-mechanics-switch-vs-pivot)).

#### 5. Retargeting Registration Collisions
`user_already_exists` is retargeted from the `password` step to the new
`sso-conflict` step on both `register` and
`register-password` steps.
In case the colliding account is SSO-only, requiring a `password` to sign in would be a dead-end for the user.
On `register-password` this collision is a race. It could happen when the same email
is registered through a provider after the `register` step checked it and
before the password is submitted.
`sso-conflict` offers every method, so a password user still recovers in one
step.

The complete target, the shipped default plus `google`; diff it against
`packages/config/defaults/default-login.json` for the delta:
[`schemas/default-login.scaffold.json`](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/docs/design/idp/schemas/default-login.scaffold.json).

## Preview and Apply

The epic requires connection configurations to be visible in the plan preview
while explicitly separating application from verification: applying changes is
never presented as proof that sign-in works.

* **Mutable, not revisioned:** the connection id is stable and the server
  revises under it (a revise call on the CRUD API, undesigned), so a hash change
  is an update, never a new outer id.
  References are by slug, so nothing re-pins.
* **Validation before upload:** the syncer runs the meta-schema and the
  validator rules from areas 1 and 2. A `client_secret` holding a literal
  rather than a reference is named as that specific mistake, since it is the
  one that would publish a credential; a missing or wrongly-typed field is
  reported as the ordinary schema error it is.
* **Secret-free previews:** previews display only the reference
  (`${{ GOOGLE_CLIENT_SECRET }}`), never a value.
  Update previews show a field diff: the syncer reads the stored connection
  through `GET /projects/{project_id}/connections/{connection_id}`, and refuses a body whose `client_secret` comes
  back as a value rather than a reference, so a resolved secret stops the
  plan instead of being printed into it.
* **Delete:** a local file delete schedules a platform delete; what the server
  does with it is the open deletion question (area 1, Open Points).
* **CRUD dependency:** create and update depend on the IdP CRUD API.
  Without it, file generation, validation, and `plan` previews still work.
* **Verification Separation:** final summaries and `next_commands` hand off to
  the test sign-in command (ticket work).
  Status copy uses "applied" and never claims sign-in is "working".

## Dependencies

| Requirement | Detail | Owed By / Target Area |
| :--- | :--- | :--- |
| **Re-enterable Sub-Journey** | Callable behind the "Sign-in methods" interface with the reuse branch as default mode. | Sign-in methods journey (ticket work, [Post-Claim Re-entry](#post-claim-re-entry)) |
| **Test Journey Handoff** | Provides execution target for exit copy; applying changes is never presented as working sign-in. | Test sign-in command (ticket work) |
| **Validation Rule** | Enforces that steps with `on_success: create_user_with_sso` route `user_already_exists`. | Validator Work (Area 2) |
| **Multi-Schema Reuse** | Multi-schema reuse logic is specified but unreachable in Epic 851's single-schema flow; activates with the post-claim schema picker. | Sign-in methods journey (ticket work, [Post-Claim Re-entry](#post-claim-re-entry)) |
| **"Skip for now" Destination** | The setup sub-journey's skip path hands the dropped provider to the Sign-in methods journey; the final summary names it. | Sign-in methods journey (ticket work) |
| **Locale Keys** | `register-sso.action.submit`, `sso-conflict.action.submit`, `sso-conflict.action.passkey`, `sso-conflict.action.sign_in`; step titles derive from step names. | Login UI / Locale Work |
| **Error Codes** | `E_CREDENTIAL_MISSING` is adopted: `plan` and `apply` raise it when a connection about to be written names a project variable the project does not hold, naming the variable and the file. `E_CANCELLED` was not adopted: cancellation exits the command rather than returning to a parent menu. | — |
| **Dev-Runtime Secret Join** | ~~Inject `.env.local` values into the engine process environment at local-runtime spawn.~~ **Not needed.** The engine resolves a connection's `${{ NAME }}` from the project's own variables when it serves the connection, so the join happens server-side for development and production alike and no value passes through the CLI's process environment. | — |
| **`create_user_with_sso`** | Meta-schema enum value plus the engine handler from area 3. | Flow meta-schema / Engine |
| **`sso_user_not_found`** | New reserved outcome, fired by ceremony resolution for an unknown subject; joins the reserved-key list and the flip table (`login` → `register`) at every enumeration site: `RESERVED_OUTCOMES` and `PURPOSE_FLIP_TARGETS` (`packages/config/src/validate.ts`), `reservedOutcomes` and `purposeFlipTargets` (`internal/domain/flow_definition_validator.go`), `applyOutcomeFlip` (`internal/domain/flow_state_machine.go`), the `transitions` description in `flow-definition.json`, the validator's three-outcome rule, and an amendment to ADR 017's SSO note ([area 3](3-social-login-flow.md#resolution-branches)). | Flow meta-schema / Engine / Validator / ADR 017 |

## Open Points

* **Flag Spelling & Multi-Select Wiring:** Settles `--auth-methods` and
  per-provider flag names with Area 2 generator recomposition, fixing the
  contract (Client IDs supplied by flag, secrets strictly excluded from argv).
* **Prefilled Console Deep-Links:** Evaluating prefilled query params (name,
  homepage, callback URL) for provider consoles (unsupported by
  Google).
* **`scaffoldedFrom` Provenance:** Pending Area 1's specification for recording
  provenance data on generated connection resources.
* **Secret Rotation UX:** Defining explicit rotation workflows. Replacing a
  secret works today — `variable set <NAME> --secret`, which is
  also what a failed publish reports — but rotating one without a sign-in
  interruption is unspecified (deferred to Area 1's secret-store spec).

## Related

- [`1-resource-model.md`](1-resource-model.md) (area 1: connection shape,
  catalog rationale, lifecycle, secrets)
- [`2-auth-method-selection.md`](2-auth-method-selection.md) (area 2: schema
  shape, validator rules)
- [`3-social-login-flow.md`](3-social-login-flow.md) (area 3: ceremony,
  outcomes, conflict route)
- [`../cli/identity-surface.md`](../cli/identity-surface.md) (earlier draft:
  `E_CREDENTIAL_MISSING`, `.env.example` stubbing, preset catalog)
- `packages/config/defaults/default-login.json` (the base the flow scaffold
  extends)
