# Flow Engine — Capabilities

> **Status:** Current
> **See also:** [Architecture](architecture.md) · [Definition Rules](flow-definition-rules.md) · [Flow Engine](flow-engine.md)

What the engine can do today, what is stubbed (returns a recognizable error),
and what is not built yet. Update this file alongside the engine — its job is
to be a fast answer to "can I build flow X right now?"

## Today

### Flow lifecycle

- `POST /flows` — mint a fresh flow handle, return the first step.
- `POST /flows/{flow_id}/submit` — advance the state machine; rotate the cookie.
- `GET /flows/{flow_id}` — re-render the current step without advancing.
- Encrypted `_zflow` cookie (`HttpOnly`, `Secure`, `SameSite=Strict`, 600s max-age).
- Cookie cleared on terminal step.
- Step error mode: same step re-rendered with `Error` set; cookie rotates to prevent replay.
- Cookie missing / invalid / expired → 401; cookie-id mismatch → 404; flow-already-completed (GET only) → 410.

### Resolution

- Direct lookup by `name` (with optional `schema_version`). Multiple matches resolve via `pickLatestFlowVersion` — a lexicographic compare over `schema_version` strings (see [Missing → Resolution](#resolution-1)).
- Audience-based resolution by `purpose` over the revisions the release pins:
  `user_schema_id` is a hard filter, then candidates score app match > team
  match > project-wide > a definition scoped elsewhere. Equal scores prefer
  newer `created_at`, then the higher ID.
- Fails with `ErrFlowDefinitionPurposeMismatch` when a name-resolved definition doesn't serve the requested purpose.

### Definitions

- `FlowDefinitionStatements` over Postgres and SQLite (the storage layer).
- Per-definition `user_schema` URL, captured into `flowengine.State` at `Start`.

### Steps & state machine

- Schema-driven `fields`: type, validation, `required`, uniqueness scope, challenge mapping from the `x-unique` annotation on user properties, or — for credential fields — the reserved `x-auth-methods#<method>` field name resolved against the schema's `x-auth-methods`.
- `actions` — user-selectable, surfaced on the capability payload. `passkey` and `passkey_register` are recognized action names that drive the passkey ceremony.
- `on_success: create_user` — hashes the password (argon2id) and applies user creation, password persistence, and the attempt's verified user + password factors in one transaction, so the new user counts as verified for the terminal handoff and the exchanged session carries real factors.
- `on_success: create_user_with_sso` — on the step an unlinked identity is collected into: prefills the provider's claims, then creates the user from the submitted values and the claims the step does not show, and links the identity, in one transaction with the attempt's user and sso factors. A submitted unique value another user holds binds that user and routes `user_already_exists` instead ([area 3](../idp/3-social-login-flow.md#engine-rules-for-prefill--confirmation)).
- `complete: redirect` and `complete: show` — terminal step classifiers.
- Implicit identifier resolution from any identifier-shaped field; routes via `user_not_found` (login flows) or `user_already_exists` (register flows) when wired, errors otherwise. The engine flips `CurrentPurpose` on the matching outcome to switch sub-flows. On an unwired `user_already_exists` the engine also drops the found user and starts a new auth attempt. The collected password stays, since it belongs to the account being created.
- Implicit password verification when a password-shaped field is present and `on_success` is not `create_user`.
- Step error path: validation failures and password rejection re-render the current step with `Error` set; the state machine does **not** advance.
- Terminal-step handoff: when a user has been resolved, calls `auth-attempt.Handoff` and returns the token + expiry on `flowengine.StepResult`.
- Field pre-fill: `CollectedData` is propagated into resolved fields before every step render so re-renders carry the user's previous input.
- Refused handoff: when the authentication policy refuses the handoff, the flow stays on the step of the action with `error.unmet_authentication_requirements` and returns no token. A created user stays. A verified check stays too, unless the step has an identifier field: that step continues on a new auth attempt and the user identifies again. A step whose action cannot be undone offers no back.

### SSO redirect

- `{action: "sso", sso_provider_id, return_target}` on a step that offers `sso_providers` pins the connection at the revision the request's release pins, issues a single-use state record on the auth attempt and emits the `sso-redirect` step with the provider's authorize URL. The flow state stays on the step the provider was picked from; the response re-seals `_zflow` and adds the browser-binding cookie ([area 3](../idp/3-social-login-flow.md#the-binding-cookie)).
- `sso_authenticated` on a register flow flips `CurrentPurpose` to `login` when it routes to a non-terminal step, so a password step after it verifies the password. A user that SSO has just created has no password, and the step rejects every one ([area 3](../idp/3-social-login-flow.md#purpose-after-sso_authenticated)).
- A provider the engine cannot start a sign-in with re-renders the step with `error.sso_unavailable`. So does a returned identity that would bind, create or link a user when the step cannot route the outcome: `sso_authenticated` for a linked or new user (a stored definition that was never validated), or `user_already_exists` on a collision (the validator does not require it). The check runs before the write, which cannot be undone, so nothing is written. A collision an earlier render bound re-renders the same way when the current step cannot route `user_already_exists`, and the user is not recorded. An unwired `sso_user_not_found` writes nothing and re-renders with `error.sso_user_not_found`. Any other unwired outcome re-renders the same way. `user_not_found` shows `error.user_not_found`, `user_already_exists` shows `error.user_already_exists`, and an outcome without a key of its own shows `error.outcome_unhandled`.
- `{action: "passkey_register", return_target}` refused because the external sign-in is not recent emits the `sso-redirect` step for the provider whose sign-in the flow bound to its user (`SSOProviderID` in the flow state), with `max_age=0`. A trip that binds nothing does not change that provider. The return binds the sign-in when its identity is linked to the flow's user, and the step renders again, whatever the step routes; any other identity, one linked to a user of another schema included, re-renders it with `error.sso_account_mismatch` and nothing is written. The bind clears the recorded provider, so the next refusal is the step error.

### Passkey ceremony (two-phase)

- `passkey` (login) and `passkey_register` (signup) actions trigger an **issue → client signs → verify** ceremony that short-circuits the field-shaped dispatch.
- **Phase 1 (issue)** — the step emits a `challenge` on the response (`method`, `challenge_id`, `options`). For login, identifier dispatch runs first so the ceremony is bound to the resolved user; `PreparePasskeyChallenge` lists that user's credential IDs in `allowCredentials` only after a completed check (password, passkey, or SSO with an identity link), and before one the verification accepts only a discoverable passkey of that user. For registration, the attempt service mints a provisional user handle (carried as `_user_id`; the persisted challenge is authoritative for provisional-or-not) so the WebAuthn `user.id` stays stable across phases.
- **Phase 2 (verify)** — the submit carries `challenge_response.proof`. Registration verify is atomic in the attempt service (ADR 056): for a provisional ceremony the user row, the credential, the verified user factor, and the check success land in one transaction; a lost uniqueness race routes `user_already_exists` after pinning the conflicting owner.
- RPID derivation: `WithRequestHostMiddleware` injects effective proto+host into the request context so handlers can derive the WebAuthn RPID when the browser omits `Origin` on same-origin fetches.

### Step response shape

- `name`, `texts` (`title_key`, `description_key`), optional `error`, optional `complete`. `description_key` is `<step>.description`, or `<step>.description.sso` when the step renders sign-in providers.
- `fields` **ordered array** of entries carrying `name`, `type`, `text_key`, `required`, optional `value`, optional `read_only`, optional `validation` ([ADR 021](../../adrs/021-ordered-arrays-for-step-fields-actions-gates.md)).
- `read_only` is set on a `create_user_with_sso` step for a field prefilled from a verified unique claim, since the submit refuses a changed value. Only string claims are prefilled and locked. A verified unique number claim renders empty, and the submit refuses any typed value ([#779](https://github.com/zitadel/nextgen/issues/779)).
- `actions` **ordered array** of entries carrying `name`, `kind`, `text_key`, and a `primary` flag. The LiquidJS template iterates the arrays in order and builds name-keyed indexes locally for lookup.
- `challenge` populated on the issue leg of a two-phase ceremony (passkey today): `method`, `challenge_id`, ceremony-specific `options`.
- `sso_providers` carries `{id, name, template}` per connection the step names, resolved on every render.
- `gates` is part of the contract but not yet emitted with content (see below).

## Stubbed (returns `ErrUnsupported`)

These contracts exist on the wire and in the state machine but reject at runtime:

- **Cross-flow transitions.** `transitions.target` with `action: "pivot"` or `action: "switch"` is rejected. `PivotStack` is defined on `flowengine.State` but never pushed.
- **Gate proofs.** Submitting a `gate_proofs` map is rejected.

`ErrFlowUnsupported` maps to HTTP 400 with `code: "flow.unsupported"`.

## Missing

Not implemented at any layer:

### Auth methods

- Magic-link, email OTP, SMS OTP challenges.
- TOTP enrollment and verification.
- SSO callback handling and identity linking.
- Recovery (`on_success: reset_credential`).

### State machine

- Pivot stack (push/pop on cross-flow transitions).
- Dynamic step injection from the policy engine (e.g. policy demands a second factor).
- Implicit policy evaluation at the terminal step — the design calls for it; today, completion is driven by definition transitions only.
- Engine-emitted outcomes beyond `user_not_found` and `user_already_exists` (`user_link_required`, `user_locked`, …) — see [ADR 017](../../adrs/017-flow-engine-auth-attempt-dispatch.md).

### On-success handlers

- `create_user` exists today; the passkey-register verify leg creates its provisional user inside the attempt service's verify transaction instead of an on_success mutation.
- `reset_credential`, `enroll_factor`, `link_sso` are referenced in design docs but unimplemented.
- The dispatch carve-out for credential establishment is `OnSuccess == create_user`; the writer-manifest generalization is open (ADR 017).

### Resolution

- `pickLatestFlowVersion` does a lexicographic compare — only correct while `schema_version` stays zero-padded `MAJOR.MINOR.PATCH`.

### Storage

- Definition `validate` and `simulate` endpoints are described in design docs but not yet exposed.
- Definition lifecycle (`activate`, `archive`, `deprecate`) is not exposed via the API — only direct repository writes today.

### Other

- Branding / template selection beyond `defaultBranding()` — the handler always returns the built-in default.
- Session integration: the engine mints `sess_*` ids but does not yet read or write durable session rows.
- `auth_request_id` and `redirect_uri` are stored on `flowengine.State` but the OIDC handshake that consumes them is out of scope.
- `redirect_uri` allowlist validation at `Start` — accepted as-supplied today.

## What you can build today

Without writing any new code, the engine supports:

- **Pure password signin** with identifier + password on separate steps, routing via `user_not_found`.
- **Pure password signup** when the identifier and the password live on the same `create_user` step. Multi-step signup needs the dispatch generalization in [ADR 017](../../adrs/017-flow-engine-auth-attempt-dispatch.md).
- **Combined login + register** when the entry step declares `user_not_found` and routes to the registration branch.
- **Passkey login** — discoverable credentials, bound to the resolved user once identifier dispatch ran; `allowCredentials` lists that user's credentials only after a completed check, so a non-discoverable key works only as a second check.
- **Passkey signup** — single step with the `passkey_register` action; the provisional user is created inside the verify transaction together with the credential.
- **Terminal `show` flows** for self-service registration without an OIDC auth request.
- **Terminal `redirect` flows** when `redirect_uri` is set at `Start` (the OIDC handshake itself is not yet wired).
