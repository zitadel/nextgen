# ADR 101: How a Login Flow Follows the Authentication Requirements

> **Status:** Draft  
> **Date:** 2026-12-14  
> **Context:** [#3757](https://github.com/zitadel/nextgen/issues/3757)  
> **Builds on:** [ADR 097](097-authentication-requirements.md)  
> **Related:** [ADR 017](017-flow-engine-auth-attempt-dispatch.md),
> [ADR 026](026-flow-action-kind.md),
> [ADR 066](066-operation-policies.md),
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md)

This ADR proposes how a login flow displays the checks that the authentication
requirements of [ADR 097](097-authentication-requirements.md) ask for.

## Context

[ADR 097](097-authentication-requirements.md) defines which verification
checks a sign-in requires. After each completed check, the server evaluates
the `authentication` policy and returns `required_factors`, the authentication
methods the user can complete next
([ADR 097 §3](097-authentication-requirements.md#3-determining-required_factors)).
While ADR 097 specifies that the login UI displays a step for each method in
`required_factors`, it leaves open how a flow definition supplies those steps
([Appendix](097-authentication-requirements.md#appendix-sequence-diagrams)).

Currently, the flow engine cannot support this behavior because step
progression is driven entirely by static transitions in the flow definition:

- A flow transitions only when a user selects an action or when the engine
  emits one of four fixed outcomes: `user_not_found`, `user_already_exists`,
  `sso_user_not_found`, or `sso_authenticated`
  ([`flow_definition_validator.go`](../../apps/api/internal/domain/flow_definition_validator.go)).
- None of these outcomes reflect policy decisions, `required_factors`, or a
  user's enrolled methods, nor does the flow definition schema support
  conditional transitions based on them.
- A single flow definition is shared across all users, whereas
  `required_factors` varies per user once the initial check completes.

A second issue arises when a user already has an active session, causing a
state mismatch between the authentication attempt and the flow:

- The attempt inherits existing checks from the session, meaning the user is
  already identified.
- However, the flow still begins at its standard entry step, which, in the
  default login flow, prompts for a user identifier.
- Submitting a second identifier causes the attempt to reject the request with
  `att.invalid_request` (`PrepareUserChallenge` in
  [`auth_attempt.go`](../../apps/api/internal/domain/auth_attempt.go)),
  trapping the user on the identifier step before they can reach subsequent
  checks like a password prompt.
- Furthermore, static flow definitions cannot dynamically present only the
  remaining factors missing from an existing session, as required for session
  reuse ([ADR 097 A.2](097-authentication-requirements.md#a2-session-reuse)).

The initial slice of passkey MFA
([#3202](https://github.com/zitadel/nextgen/issues/3202)) bypasses this
limitation for standard sign-ins:

- The `password-passkey` flow definition hardcodes a passkey step immediately
  following the password step
  ([#3476](https://github.com/zitadel/nextgen/issues/3476)).
- A sign-in that fails to satisfy the policy will remain on the current step
  and surface `error.unmet_authentication_requirements`
  ([#3478](https://github.com/zitadel/nextgen/issues/3478)).

However, a formal architectural decision is still required to handle the
remaining flows in the first slice:

- Flows initiated by a user with an existing session
  ([#3483](https://github.com/zitadel/nextgen/issues/3483)).
- Flows launched via a passkey enrollment link
  ([#3511](https://github.com/zitadel/nextgen/issues/3511)).
- Sign-up flows where the policy rejects the attempt after user creation
  ([#3992](https://github.com/zitadel/nextgen/issues/3992)).

Having the engine inject steps outside of a flow definition is an established
pattern. For third-party client sign-ins, the engine injects a `consent` step
before completing the flow, even though `consent` is never declared in a flow
definition. By reserving the `consent` step name and injecting it at the
engine level, the system guarantees it cannot be bypassed by editing a flow
definition
([ADR 081 §11](081-customer-hosted-login-and-oidc-provider.md#11-consent-and-account-choice-are-flow-steps)).
This ADR adopts the same mechanism to resolve missing authentication checks.

## Decision

This ADR introduces one new step, `authentication_requirements`. It is the
step on which a user completes the checks that a sign-in still needs. The
step displays **the methods that the user has enrolled and still has to
verify**, such as a passkey after a password. When no enrolled method can meet
the requirements, the step displays **the action to enroll a passkey**
instead. No flow definition declares the step. The engine provides it, as it
provides the `consent` step, and reserves its name. The sections below decide
when the step is displayed, what it displays, and how a flow starts on it and
completes after it.

### 1. The engine provides the step for the missing checks

Whenever a flow has a known user and an incomplete attempt, the engine
dynamically generates and displays the `authentication_requirements` step
rather than pulling it from a flow definition or policy. Specifically, the
`authentication` policy only evaluates whether to allow or deny an attempt,
while the `auth.attempt.hand_off` operation reports the remaining methods the
user can complete, which the engine then uses to construct the step
([ADR 066, Amendment (2026-12-09)](066-operation-policies.md#amendment-2026-12-09-no-require-decision)).

**When the step is displayed.** Both conditions, a known user and an
incomplete attempt, must be met:

- **Known user:** A user is considered known once the attempt contains a
  verified password, passkey or external sign-in, or when the flow starts from
  a signed-in session or a passkey enrollment link
  ([§3](#3-a-flow-for-a-known-user)). Entering an identifier alone does not
  count; therefore, the step is never displayed before the first check
  completes, ensuring every user sees the exact same initial steps
  ([ADR 097 §3, Anti-Enumeration Rules](097-authentication-requirements.md#anti-enumeration-rules)).
  For instance, in the default login flow (identifier, then password), users
  with and without a passkey both see the identifier step followed by the
  password step. Only after password verification do their paths diverge on
  the `authentication_requirements` step.
- **Incomplete attempt:** An attempt is incomplete while its checks do not
  meet the policy or what the authorization request asks, such as `max_age`.
  Flow definitions whose steps already collect all required checks are
  unaffected. For example, in the
  `password-passkey` flow definition, a user who completes both password and
  passkey verification via predefined steps has a complete attempt upon
  reaching the terminal step, so the flow proceeds to the terminal step
  without the `authentication_requirements` step.

A flow started from a passkey enrollment link is the one exception: the step
is displayed until the passkey is enrolled, even when the attempt is already
complete ([§3](#3-a-flow-for-a-known-user)).

**Where the step is displayed in a flow.** A flow starting at its purpose's
entry step executes its defined steps normally. Whenever an action would
transition to a terminal step while the attempt remains incomplete, the engine
intercepts the transition, displays the `authentication_requirements` step,
and defers the terminal step until the checks are satisfied. When required,
the `consent` step continues to appear after `authentication_requirements`
([§6](#6-consent-and-events)).

**Which purposes have the step.** The `authentication_requirements` step
depends on the attempt, not on the purpose of the flow. The engine displays
the `authentication_requirements` step in a flow of any purpose when an
action would transition to a terminal step while the attempt is incomplete.
A sign-up that ends without a passkey therefore displays the
`authentication_requirements` step under `register`
([#3992](https://github.com/zitadel/nextgen/issues/3992)).

A flow of the `login` purpose starts on the `authentication_requirements`
step in two cases ([§3](#3-a-flow-for-a-known-user)):

- The flow is started from a passkey enrollment link.
- The flow is started for a signed-in session whose proof does not meet the
  policy or the authorization request.

The diagrams below show the `login` purpose of `default-login`.
Today the flow has only the steps of the flow definition:

```mermaid
flowchart LR
    identifier -->|submit| password
    password -->|submit| done([done])
```

With this ADR, the flow definition is unchanged. The engine displays the
`authentication_requirements` step between the `password` step and the
terminal step `done` while the attempt is incomplete. A flow for a signed-in
session or a passkey enrollment link starts directly on the
`authentication_requirements` step, so the user sees neither the `identifier`
step nor the `password` step ([§3](#3-a-flow-for-a-known-user)):

```mermaid
flowchart LR
    identifier -->|submit| password
    password -->|submit| check{Attempt<br/>complete?}
    check -->|yes| done([done])
    check -->|no| ar[authentication_requirements]
    known([Session or<br/>enrollment link]) --> ar
    ar -->|check completed| check

    classDef engine stroke-dasharray: 5 5
    class ar,check engine
```

The dashed nodes are provided by the engine and are not part of the flow
definition.

**What happens on the step.** The user completes one verification check per
submission, after which the server re-evaluates the policy. If the attempt
remains incomplete, the engine re-renders the `authentication_requirements`
step with the updated list of remaining methods; once complete, the flow
proceeds to the deferred terminal step.

**What the step is made of.** To the client, `authentication_requirements`
looks identical to a standard flow-definition step, though its name is
reserved and its internal state representation differs:

- **Reserved step name:** Like `consent` and `account_choice`,
  `authentication_requirements` is reserved in the flow-definition
  meta-schema. Both the server and `@zitadel/config` validators reject any
  flow definition that declares a step with this name.
- **Client payload and UI compatibility:** The client receives standard step
  fields, actions, and text keys. For passwords and passkeys, the engine
  constructs the step using primitives the login component already supports,
  specifically the password field and the `passkey` and `passkey_register`
  action types. Consequently, the login UI renders the step without code
  changes, requiring only new localization keys. Future authentication methods
  that require new UI primitives (such as a TOTP enrollment secret) will
  extend the OpenAPI contract and login component alongside the method's
  implementation.
- **Flow state storage:** The engine stores `authentication_requirements` as
  the active step in the flow state while preserving the deferred terminal
  step for later transition. This differs from `consent`, which keeps the
  terminal step active and relies on a state marker
  ([`completion.go`](../../apps/api/internal/flowengine/completion.go)). A
  simple marker suffices for `consent` because the user only accepts or
  declines, whereas `authentication_requirements` must handle interactive
  submissions, such as password entry, passkey ceremonies, or external
  provider redirects, which the engine cannot process while positioned on a
  terminal step.

### 2. What the step displays

The engine constructs the `authentication_requirements` step from two inputs:

- **`required_factors`:** Lists the enrolled methods the user still needs to
  verify.
- **The constraints of the `factor_enrollment` policy:** Hold the settings
  `first_enrollment` and `factor_enrollment_link_seconds` of the release
  ([Constraints](../design/policies/3-constraints.md)). The engine reads the
  constraints to decide whether the step displays the enrollment action.

As long as `required_factors` is non-empty, the step displays those
verification methods. Once `required_factors` is empty and the attempt remains
incomplete, the step displays the enrollment action instead, provided the
enrollment can succeed.

**Verification methods in `required_factors`.** The list is specific to the
user: it holds only the methods that this user has enrolled and still has to
verify
([ADR 097 §3](097-authentication-requirements.md#3-determining-required_factors)).
The step carries all of them at the same time, so for a user whose list holds
`password` and `passkey`, the step has the password field and the `passkey`
action. The login component renders each method as follows:

- **Password:** A password input field paired with a `submit` action.
- **Passkey:** A `passkey` action.
- **External sign-in:** Available identity providers (`sso_providers`),
  rendered identically to a flow definition's identifier step.

Completing a single strong check can clear multiple entries at once. For
instance, a passkey with user verification satisfies `mfa_enabled` on its own
([ADR 097 §1](097-authentication-requirements.md#1-model)); once verified, the
user will not be prompted for a password even if both were previously offered
on the same step.

`required_factors` also includes any prerequisite checks a user must complete
before enrolling a new method
([ADR 097 §4.3](097-authentication-requirements.md#43-first-enrollment),
rule 1), even when those checks alone cannot satisfy the policy. For example,
a user with a password and TOTP who requires a phishing-resistant method will
first verify both via `required_factors` before being prompted to enroll a
passkey
([ADR 097 A.4](097-authentication-requirements.md#a4-sensitive-action),
case 3). The engine has no rule of its own for these checks. The
`auth.attempt.hand_off` operation includes them in `required_factors` when it
computes the list, and the engine displays the methods of the list.

**Method enrollment.** When a user's enrolled methods cannot satisfy
`mfa_enabled` or `phishing_resistance_enabled`, they must enroll a new method
before sign-in can complete
([ADR 097 §4.3](097-authentication-requirements.md#43-first-enrollment)). At
this point, the step displays a single `passkey_register` action
(as passkeys are currently the only method supported for in-flow action
enrollment), ensuring verification checks always precede enrollment.

The `passkey_register` action is displayed only when the enrollment can
succeed. The engine does not evaluate `auth.factor.enroll` to decide this,
because no enrollment takes place when the step is displayed. The engine
reads the constraints of the `factor_enrollment` policy and applies them to
how the flow originated. The table shows whether the step displays
`passkey_register`:

| Flow origin | `first_enrollment` is `none` or unset | `first_enrollment` is `admin` |
| --- | --- | --- |
| Sign-in or existing signed-in session | Yes | No, when the passkey would be the user's first method of its factor type. Yes otherwise |
| Sign-up | Yes | Yes |
| Passkey enrollment link | Yes | Yes |

In a passkey enrollment link flow, the action is displayed only while the
link has not exceeded `factor_enrollment_link_seconds`.

The attempt's checks must also meet the built-in enrollment rules of ADR 097
([§4.3](097-authentication-requirements.md#43-first-enrollment) rule 1,
[§4.5](097-authentication-requirements.md#45-external-sign-in) rule 5).
Otherwise, or when ADR 097 refuses the attempt
([§3](097-authentication-requirements.md#3-determining-required_factors)),
the action is omitted, leaving the user with no method to complete
([§5](#5-a-user-who-can-complete-no-method)).

The `auth.factor.enroll` operation evaluates the `factor_enrollment` policy
when the user submits `passkey_register`, and that evaluation decides the
enrollment.

**Action naming and text keys.** The step assigns the fixed action names
`submit`, `passkey`, and `passkey_register` to match the conventions of
default flow definitions. These names cannot vary because the default login
template positions elements by action name rather than action type, for
example, rendering `passkey` in a dedicated slot beneath other actions
([`default.liquid`](../../packages/components/src/orchestrator/templates/default.liquid)).
Action localization keys follow the standard flow-definition step pattern
(e.g., `authentication_requirements.action.passkey`).

**Title and description keys.** One title cannot fit every case of the
`authentication_requirements` step, so the engine sends nested keys for the
title and the description. The first level is the purpose of the flow, and
the second level is what the step displays:

| What the step displays | Title key in a `login` flow |
| --- | --- |
| Methods to verify | `authentication_requirements.login.verify.title` |
| An enrollment action | `authentication_requirements.login.enroll.title` |
| No field and no action, only the text to contact an administrator ([§5](#5-a-user-who-can-complete-no-method)) | `authentication_requirements.login.contact_admin.title` |

A flow of the `register` purpose has the same keys with `register` in place
of `login`, and the description keys end in `description`. A title does not
name a method, because the step can carry several methods. The method is in
the key of the action.

**Example.** When `required_factors` holds `password` and `passkey`, as it
does for a signed-in user whose checks are older than `max_age` allows, the
step carries the password field with the `submit` action, and the `passkey`
action. As on the password step of a flow definition, the server sends the
user's identifier in the `identifier` object for a password manager
([`flow-step.yaml`](../../apps/api/api/openapi/components/flows/flow-step.yaml)):

```json
{
  "name": "authentication_requirements",
  "purpose": "login",
  "texts": {
    "title_key": "authentication_requirements.login.verify.title",
    "description_key": "authentication_requirements.login.verify.description"
  },
  "identifier": { "value": "alice@acme.com", "autocomplete": "username" },
  "fields": [
    {
      "name": "x-auth-methods#password",
      "type": "password",
      "text_key": "authentication_requirements.field.password",
      "autocomplete": "current-password",
      "required": true
    }
  ],
  "actions": [
    {
      "name": "submit",
      "kind": "submit",
      "text_key": "authentication_requirements.action.submit",
      "primary": true
    },
    {
      "name": "passkey",
      "kind": "passkey",
      "text_key": "authentication_requirements.action.passkey"
    }
  ],
  "gates": {}
}
```

When the user has no method left to verify and may enroll a passkey, the
`authentication_requirements` step carries only the `passkey_register`
action:

```json
{
  "name": "authentication_requirements",
  "purpose": "login",
  "texts": {
    "title_key": "authentication_requirements.login.enroll.title",
    "description_key": "authentication_requirements.login.enroll.description"
  },
  "fields": [],
  "actions": [
    {
      "name": "passkey_register",
      "kind": "passkey_register",
      "text_key": "authentication_requirements.action.passkey_register",
      "primary": true
    }
  ],
  "gates": {}
}
```

### 3. A flow for a known user

When a flow is initiated for an existing signed-in session or from a passkey
enrollment link, it is bound to a single user from the very first request.
These flows retain the `login` purpose but begin directly on the
`authentication_requirements` step rather than the flow definition's entry
step, bypassing all steps defined in the flow definition.

**Flow purpose.** The client passes `login` as usual, leaving the server to
select the starting step. Because choosing between the entry step and
`authentication_requirements` depends on the session's existing proof and the
serving release's policy, neither of which is visible to the client, the
client cannot make this determination. Accordingly, this ADR introduces no new
purpose for a signed-in session. A flow started from a passkey enrollment
link also keeps the `login` purpose, because the link's user is already
registered and the flow ends with the user signed in
([#3511](https://github.com/zitadel/nextgen/issues/3511), open question 1).
`reauth` and `recovery` remain unimplemented in the engine.

**Where the flow starts.** The server selects the starting step when the flow
is created. The diagram displays the decisions, and the numbered items after
it describe them in the same order:

```mermaid
flowchart LR
    start([createFlow with<br/>purpose login]) --> link{Passkey<br/>enrollment link?}
    link -->|yes| ar[authentication_requirements]
    link -->|no| sess{Signed-in session?<br/>cookie or session_id}
    sess -->|no| entry[Entry step]
    sess -->|yes| elig{Active session of<br/>the requested user?}
    elig -->|no| entry
    elig -->|yes| proof{Proof meets the policy<br/>and the request?}
    proof -->|no| ar
    proof -->|yes| consent{Client needs<br/>consent?}
    consent -->|yes| entry
    consent -->|no| done[Terminal step]

    classDef step fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    class ar,entry,done step
```

The diagram shows a request that may display a page. An authorization request
with `prompt=none` never starts on a step: where the diagram ends on the entry
step or on the `authentication_requirements` step, the server redirects back
to the client with `login_required`, or with `consent_required` when only the
consent is missing (items 4 and 5).

1. **Passkey enrollment link.** A flow that is authorized by a passkey
   enrollment link is bound to the user for whom the administrator generated
   the link ([#3511](https://github.com/zitadel/nextgen/issues/3511)), so it
   starts on the `authentication_requirements` step.
2. **Signed-in session.** Without a link, the starting step depends on a
   signed-in session, which reaches the server as the browser session of an
   authorization request
   ([ADR 097 §4.1](097-authentication-requirements.md#41-sign-in-and-session-reuse)),
   or as the `session_id` and `session_token` that the client passes to
   `createFlow` ([#3483](https://github.com/zitadel/nextgen/issues/3483)). A
   flow without a session starts at the entry step.
3. **Active session of the requested user.** A session cannot be used for the
   request in the following cases, and the flow then starts at the entry step
   against a new anonymous session, matching existing behavior
   (`sessionMayAnswer` in
   [`flow.go`](../../apps/api/internal/service/flow.go)):

   - **Another user is requested:** `login_hint` specifies a different user than
     the session owner, or the request includes `prompt=select_account` or
     `prompt=create`.
   - **The session or user is invalid:** Either the session or its associated
     user is inactive.
   - **User schema mismatch:** The session's user does not belong to the flow
     definition's user schema. `createFlow` with `session_id` rejects sessions
     whose user falls outside the schema
     ([#2049](https://github.com/zitadel/nextgen/issues/2049)).
   - **Non-login purpose:** The page requests `register` or any purpose other
     than `login`.
   - **Client identity not assured:** If the client's identity is not assured,
     the user is routed to a standard sign-in page so they can see which client
     is requesting authentication.

   Requests with `prompt=login` or `max_age` are not among these cases,
   because a session whose checks are older than the request allows still
   belongs to the right user, and only its proof does not meet the request.
4. **Proof.** When the proof of the session does not meet the policy or the
   request, the flow starts on the `authentication_requirements` step for the
   existing session, and `required_factors` lists every check the user must
   repeat
   ([ADR 097 A.4](097-authentication-requirements.md#a4-sensitive-action),
   case 2). The exception is an authorization request with `prompt=none`,
   which asks the server to answer without displaying anything to the user,
   so the server redirects back to the client with `login_required`
   ([ADR 097 §4.2](097-authentication-requirements.md#42-step-up-and-reauthentication-sensitive-actions)).

   Currently, sessions failing `max_age` initiate a flow against a new anonymous
   session (`resolveFlowSession` in
   [`flow.go`](../../apps/api/internal/service/flow.go)), and sessions failing
   `mfa` will behave identically once
   [#3746](https://github.com/zitadel/nextgen/issues/3746) evaluates sessions
   against the policy.
5. **Consent.** A session whose proof is sufficient goes straight to the
   terminal step
   ([ADR 097 A.2](097-authentication-requirements.md#a2-session-reuse),
   case 1), unless the client still needs consent, in which case the flow
   starts at the entry step as it does today ([§6](#6-consent-and-events)).
   The exception is again an authorization request with `prompt=none`, which
   the server redirects back to the client with `consent_required`
   ([ADR 081, Amendment (2026-12-02)](081-customer-hosted-login-and-oidc-provider.md#amendment-2026-12-02-85-what-a-request-asks-of-the-sign-in)).

**Initial flow state.** Upon flow creation, the server records the user of the
session or the link in the flow state, and the underlying attempt inherits any
checks already present on the session
([`auth_attempt.go`](../../apps/api/internal/service/auth_attempt.go)).
Exposing a user's available authentication methods prior to a flow check is
acceptable here, unlike in a standard sign-in
([§1](#1-the-engine-provides-the-step-for-the-missing-checks)), because the
session token already proves the user's identity, or an administrator
explicitly issued and delivered the enrollment link to that specific user.

**Required checks in a passkey enrollment link flow.** The link substitutes
only for the checks the user cannot perform on their own
([ADR 097 §4.3](097-authentication-requirements.md#43-first-enrollment),
rules 1 and 4). The server cannot tell a lost passkey from a passkey the
link's user still holds, so in a passkey enrollment link flow
`required_factors` leaves out the passkey check whenever the link's user has
a passkey, and lists only the other enrolled methods of the link's user:

| Enrolled methods of the link's user | Displayed on step prior to enrollment |
| --- | --- |
| Password only | Password prompt |
| A passkey only | Nothing (proceeds directly to enrollment) |
| A passkey and a password | Password prompt |
| External sign-in only | Identity provider sign-in |
| No enrolled methods | Nothing (proceeds directly to enrollment) |

A passkey enrollment link flow completes only after the enrollment, so on a
release without `mfa_enabled`, where the password alone completes the attempt,
the step still displays `passkey_register` afterwards. Because the link is
issued for one specific user, any external sign-in that returns a different
user than the link's target user is rejected
([#3511](https://github.com/zitadel/nextgen/issues/3511)).

**Flow completion.** Once the attempt satisfies all requirements, the flow
terminates just like a standard sign-in, even though no flow-definition
transition led to a terminal step:

- **With an authorization request:** The flow redirects back to the client,
  overriding any terminal step defined in the flow definition
  ([`completion.go`](../../apps/api/internal/flowengine/completion.go)).
- **Without an authorization request:** The flow advances to the first
  terminal step listed in the flow definition's step order.

For session-bound flows, exchanging the handoff appends the newly verified
checks to the existing session, keeping the user signed in under the same
session ID ([ADR 097 A.2](097-authentication-requirements.md#a2-session-reuse)).

### 4. Steps of the flow definition

The `authentication_requirements` step only appends to a flow; the engine
never skips a step defined in the flow definition, even if the attempt already
satisfies the policy by the time that step is reached
([#3202](https://github.com/zitadel/nextgen/issues/3202) §3.3, "Preserve
configured steps"). For instance, the `password-passkey` flow definition
places a `passkey` step after the `password` step. On a release where
`mfa_enabled` is not enabled, verifying the password alone completes the
attempt, yet the flow still presents the configured `passkey` step.

The sole exception is a flow for a known user
([§3](#3-a-flow-for-a-known-user)). In shipped login definitions, every step
under the `login` purpose collects an identifier, a password, or a passkey,
which a known-user flow either already has or collects on the
`authentication_requirements` step.

### 5. A user who can complete no method

After a completed check, a user can be left with no method to complete: no
enrolled method is left to verify, and the `passkey_register` action is not
displayed because the enrollment cannot succeed
([§2](#2-what-the-step-displays)). A user who has only a password, under a
release with `mfa_enabled` and `first_enrollment: admin`, is in this position
once the password is verified
([ADR 097 A.1](097-authentication-requirements.md#a1-sign-in), case 4). The
`authentication_requirements` step would have nothing to display, and the
sign-in cannot complete until an administrator issues a passkey enrollment
link for the user
([ADR 097 §4.3](097-authentication-requirements.md#43-first-enrollment),
rule 3).

**What the user sees.** No handoff and no code are issued, and what happens
next depends on whether a client is waiting for an answer:

- **With an authorization request:** The flow redirects to the client with the
  error `unmet_authentication_requirements`, as it already does for
  `login_required` (`Refuse` in
  [`auth_request.go`](../../apps/api/internal/flowengine/auth_request.go)).
- **Without an authorization request:** The flow stays on the
  `authentication_requirements` step, which displays only a text telling the
  user to contact an administrator
  ([#3517](https://github.com/zitadel/nextgen/issues/3517)).

**Refused submissions.** The result above applies only when the step has
nothing to display. Whenever a step displays an action and the server refuses
its submission, the flow instead stays on that step with the step error
`error.unmet_authentication_requirements`, and the user can still choose
another action ([#3523](https://github.com/zitadel/nextgen/issues/3523)). For
instance, a flow from a passkey enrollment link displays the
`passkey_register` action, and the link exceeds
`factor_enrollment_link_seconds` before the user submits it.

### 6. Consent and events

**Consent.** The `consent` step always appears after
`authentication_requirements`, never before it. Because the engine evaluates
consent only when it completes a flow (`completeFlow` in
[`completion.go`](../../apps/api/internal/flowengine/completion.go)), and a
flow on the `authentication_requirements` step completes only once the attempt
is complete ([§1](#1-the-engine-provides-the-step-for-the-missing-checks),
[§3](#3-a-flow-for-a-known-user)), users
are prompted for consent only after all required checks succeed. Consequently,
a user who cannot complete any method
([§5](#5-a-user-who-can-complete-no-method)) is never asked for consent.

Sessions that already hold sufficient proof but still require client consent
remain unaffected; those flows continue to start at the entry step as they do
today
([ADR 081, Amendment (2026-12-02)](081-customer-hosted-login-and-oidc-provider.md#amendment-2026-12-02-85-what-a-request-asks-of-the-sign-in)).

**Events.** This ADR introduces no new events. The engine consumes the policy
evaluations the server already performs for the attempt, which are recorded as
policy decision events
([ADR 097 §1](097-authentication-requirements.md#evaluation-triggers-and-timing),
[ADR 093](093-policy-decision-events.md)).

Reading the constraints of the `factor_enrollment` policy to display the step
([§2](#2-what-the-step-displays)) records no event
([ADR 093 §5](093-policy-decision-events.md#5-what-an-operation-does)). For a
user who can complete no method
([§5](#5-a-user-who-can-complete-no-method)), the events therefore hold the
denied evaluation of `auth.attempt.hand_off` with the rule `mfa_enabled`, and
no event names `first_enrollment`.

Any flow terminating in a redirect with
`unmet_authentication_requirements`
([§5](#5-a-user-who-can-complete-no-method)) is emitted as
`auth.request.refused`, matching all other refused authorization requests
(`Refuse` in
[`flow_auth_request.go`](../../apps/api/internal/service/flow_auth_request.go)).

### 7. Release validation

Currently, when `mfa_enabled` is active, a release is accepted only if each of
its flow definitions can reach a `passkey` action under the `login` purpose
and a `passkey_register` action under the `register` purpose
(`validateReleaseMFAFlow` in
[`release_validator.go`](../../apps/api/internal/domain/release_validator.go)).
This validation was required when flow definitions had to supply the passkey
step statically. Once the engine dynamically provides the
`authentication_requirements` step for flows starting at an entry step, the
validation rules update as follows:

- **The flow-definition checks are removed:** A user who has a password
  completes the first check in any login flow definition, and the engine then
  displays the passkey check or `passkey_register` on the
  `authentication_requirements` step ([§2](#2-what-the-step-displays)).
  Likewise, a sign-up that finishes without a passkey leaves the attempt
  incomplete, causing the engine to display `passkey_register`
  ([#3992](https://github.com/zitadel/nextgen/issues/3992)). Flow definitions
  no longer need to declare either action, so `default-login` can be released
  with `mfa_enabled`.
- **A passkey-only user still relies on the flow definition:** Because
  `authentication_requirements` is never shown before the initial check
  ([§1](#1-the-engine-provides-the-step-for-the-missing-checks)), a user whose
  only method is a passkey needs a `passkey` action in the flow definition to
  complete their first check. Such a user exists only when an administrator
  onboards them without a password. The administrator unblocks them by adding
  a `passkey` action to the flow definition, by issuing a new enrollment link,
  or by setting a password.
- **The schema checks remain:** The user schema must still enable passkeys,
  and the release must still configure `first_enrollment`.

## Pros and cons

**Pros.**

- **Every login flow definition satisfies policy requirements:** Flow
  definitions no longer require dedicated steps for secondary checks or
  enrollment, allowing projects using `default-login` to enable `mfa_enabled`
  without modifying their flow structure. The path-based release validation
  rule from ADR 097
  ([§2](097-authentication-requirements.md#2-policy-configuration),
  [§4.1](097-authentication-requirements.md#41-sign-in-and-session-reuse),
  rule 2) is removed ([§7](#7-release-validation)).
- **Known-user flows complete seamlessly:** Signed-in users and passkey
  enrollment link holders complete only their missing verification checks
  without re-entering an identifier
  ([#3483](https://github.com/zitadel/nextgen/issues/3483),
  [#3511](https://github.com/zitadel/nextgen/issues/3511)).
- **Sign-ups no longer leave users locked out:** Any registration flow that
  ends without enrolling a passkey automatically transitions to the
  `authentication_requirements` step so the user can complete enrollment
  ([#3992](https://github.com/zitadel/nextgen/issues/3992)).
- **Flow edits cannot bypass security requirements:** Because the engine
  injects the step dynamically and reserves its name, just like `consent`, the
  step is enforced regardless of how a flow definition is customized.

**Cons.**

- **Step fields and actions are fixed by the engine:** While customers can
  customize text keys and layout in the login template as with any step, they
  cannot alter which fields or actions the engine includes.
- **New methods depend on engine-level support:** Although adding a method
  like TOTP automatically propagates to every flow definition without
  configuration edits, it cannot be offered until the engine, OpenAPI
  contract, and login component all implement support for it
  ([§1](#1-the-engine-provides-the-step-for-the-missing-checks)).
- **Shared browser account switching remains limited:** A flow initiated for
  an existing session skips the identifier step, so another person cannot
  sign in from it until the reserved `account_choice` step exists
  ([ADR 081 §11](081-customer-hosted-login-and-oidc-provider.md#11-consent-and-account-choice-are-flow-steps),
  [Open questions](#open-questions)).

## Rejected alternatives

- **Routing via an engine outcome to a flow-defined step:** While listed as an
  alternative in [#3757](https://github.com/zitadel/nextgen/issues/3757),
  static flow-definition steps are identical for all users and cannot
  dynamically filter down to a user's enrolled methods. Moreover, every
  existing flow definition, including customer-authored ones, would have to
  explicitly wire up the transition and target step before users could satisfy
  the policy.
- **Keeping only the static passkey step and refusal behavior from the first
  slice:** Although this handles standard sign-ins that begin at the entry
  step ([#3476](https://github.com/zitadel/nextgen/issues/3476),
  [#3478](https://github.com/zitadel/nextgen/issues/3478)), it fails for
  existing-session and passkey-enrollment-link flows, which are already bound
  to a user and cannot pass through the initial identifier step.

## Open questions

1. **Steps of another kind in a flow for a known user.** A flow for a known
   user displays no step of the flow definition
   ([§4](#4-steps-of-the-flow-definition)). No shipped step is affected, but a
   customer's step that collects something other than a check would be left
   out. Whether this meets "Preserve configured steps"
   ([#3202](https://github.com/zitadel/nextgen/issues/3202) §3.3) is a
   question for product.
2. **A second person on a browser session with `max_age` or `prompt=login`.**
   Today such a request starts a sign-in at the entry step, where another
   person can sign in. Once the flow starts on the
   `authentication_requirements` step for the session
   ([§3](#3-a-flow-for-a-known-user)), that person has no way to the entry
   step until the `account_choice` step exists, and
   [#3620](https://github.com/zitadel/nextgen/issues/3620) covers
   `prompt=select_account` only.
