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
  reaching the terminal step, so the engine injects nothing.

A flow started from a passkey enrollment link is the one exception: the step
is displayed until the passkey is enrolled, even when the attempt is already
complete ([§3](#3-a-flow-for-a-known-user)).

**Where the step is displayed in a flow.** A flow starting at its purpose's
entry step executes its defined steps normally. Whenever an action would
transition to a terminal step while the attempt remains incomplete, the engine
intercepts the transition, displays the `authentication_requirements` step,
and defers the terminal step until the checks are satisfied. This step is
appended to the flow rather than replacing existing steps. When required, the
`consent` step continues to appear after `authentication_requirements`
([§6](#6-consent-and-events)).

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
- **The `auth.factor.enroll` decision:** Determines whether the user is
  permitted to enroll a new method.

As long as `required_factors` is non-empty, the step displays those
verification methods. Once `required_factors` is empty and the attempt remains
incomplete, the step displays the enrollment action instead, provided the
enrollment can succeed.

**Verification methods in `required_factors`.** Following each completed
check, `required_factors` contains only the enrolled methods the user still
needs to verify
([ADR 097 §3](097-authentication-requirements.md#3-determining-required_factors)).
The step carries a field or an action for each entry in the list, which the
login component renders:

- **Password:** A password input field paired with a `submit` action.
- **Passkey:** A `passkey` action.
- **External sign-in:** Available identity providers (`sso_providers`),
  rendered identically to a flow definition's identifier step.

Unenrolled methods are excluded from `required_factors`, so a user with only a
password will not see a `passkey` action. Additionally, completing a single
strong check can clear multiple entries at once. For instance, a passkey with
user verification satisfies `mfa_enabled` on its own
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
case 3). The engine does not work out which checks come before an
enrollment. The engine displays the methods of the list as it does in every
other case. The checks themselves are decided in
[#3483](https://github.com/zitadel/nextgen/issues/3483) for a session flow
and in [#3511](https://github.com/zitadel/nextgen/issues/3511) for a link
flow. [#3753](https://github.com/zitadel/nextgen/issues/3753) does not yet
put these checks into `required_factors`
([Open questions](#open-questions)).

**Method enrollment.** When a user's enrolled methods cannot satisfy
`mfa_enabled` or `phishing_resistance_enabled`, they must enroll a new method
before sign-in can complete
([ADR 097 §4.3](097-authentication-requirements.md#43-first-enrollment)). This
state occurs when `required_factors` is empty while the attempt is still
incomplete. At this point, the step displays a single `passkey_register` action
(as passkeys are currently the only method supported for in-flow action
enrollment), ensuring verification checks always precede enrollment.

The `passkey_register` action is displayed only when the enrollment can
succeed: `auth.factor.enroll` (which evaluates the `factor_enrollment`
policy) returns `allow`, and the attempt's checks meet the built-in
enrollment rules of ADR 097
([§4.3](097-authentication-requirements.md#43-first-enrollment) rule 1,
[§4.5](097-authentication-requirements.md#45-external-sign-in) rule 5).
Otherwise, or when ADR 097 refuses the attempt
([§3](097-authentication-requirements.md#3-determining-required_factors)),
the action is omitted, leaving the user with no available methods to
complete. The sign-in stops here, and the user needs a passkey enrollment
link from an administrator ([§5](#5-a-user-who-can-complete-no-method)). The
decision of `auth.factor.enroll` depends on how the flow originated:

| Flow origin | `auth.factor.enroll` decision |
| --- | --- |
| Sign-in or existing signed-in session | `allow` if `first_enrollment` is `none` or unset on the release; `deny` for the first method of a factor type when `first_enrollment` is `admin` |
| Passkey enrollment link | `allow` regardless of `first_enrollment` (as the attempt is admin-authorized), provided the link has not exceeded `factor_enrollment_link_seconds` |
| Sign-up | `allow` (`first_enrollment` is not enforced during registration) |

**Action naming and text keys.** The step assigns the fixed action names
`submit`, `passkey`, and `passkey_register` to match the conventions of
default flow definitions. These names cannot vary because the default login
template positions elements by action name rather than action type, for
example, rendering `passkey` in a dedicated slot beneath other actions
([`default.liquid`](../../packages/components/src/orchestrator/templates/default.liquid)).
Action localization keys follow the standard flow-definition step pattern
(e.g., `authentication_requirements.action.passkey`).

### 3. A flow for a known user

When a flow is initiated for an existing signed-in session or from a passkey
enrollment link, it is bound to a single user from the very first request.
These flows retain the `login` purpose but begin directly on the
`authentication_requirements` step rather than the flow definition's entry
step, bypassing all steps defined in the flow definition.

**How the flow starts.** A flow begins with a known user in three scenarios:

- **Authorization request with an active browser session:** If a session
  cannot fulfill an authorization request solely because its existing
  authentication proof fails to meet policy or request requirements, the
  server starts the flow against that session
  ([ADR 097 §4.1](097-authentication-requirements.md#41-sign-in-and-session-reuse)).
  Currently, sessions failing `max_age` initiate a flow against a new
  anonymous session (`resolveFlowSession` in
  [`flow.go`](../../apps/api/internal/service/flow.go)), and sessions failing `mfa` will behave
  identically once [#3746](https://github.com/zitadel/nextgen/issues/3746)
  evaluates sessions against the policy.
- **`createFlow` with `session_id` and `session_token`:** The client
  explicitly specifies the signed-in session
  ([#3483](https://github.com/zitadel/nextgen/issues/3483)).
- **`createFlow` authorized via a passkey enrollment link:** The flow is bound
  to the user for whom the administrator generated the link
  ([#3511](https://github.com/zitadel/nextgen/issues/3511)).

**Flow purpose.** The client passes `login` as usual, leaving the server to
select the starting step. Because choosing between the entry step and
`authentication_requirements` depends on the session's existing proof and the
serving release's policy, neither of which is visible to the client, the
client cannot make this determination. Accordingly, this ADR introduces no new
purpose; `reauth` and `recovery` remain unimplemented in the engine, and
passkey enrollment link flows also run under `login`
([#3511](https://github.com/zitadel/nextgen/issues/3511), open question 1).

**Initial flow state.** Upon flow creation, the server binds the session or
link user to the flow state, and the underlying attempt inherits any checks
already present on the session
([`auth_attempt.go`](../../apps/api/internal/service/auth_attempt.go)). The
`authentication_requirements` step identifies the user and populates its
content per [§2](#2-what-the-step-displays). Exposing a user's available
authentication methods prior to a flow check is acceptable here, unlike in a
standard sign-in
([§1](#1-the-engine-provides-the-step-for-the-missing-checks)), because the
session token already proves the user's identity, or an administrator
explicitly issued and delivered the enrollment link to that specific user.

**Fallback to the entry step.** The server starts on
`authentication_requirements` only when the session is eligible to answer for
the user and lacks only sufficient authentication proof. A session whose proof
is sufficient completes the flow without a step
([ADR 097 A.2](097-authentication-requirements.md#a2-session-reuse), case 1).
A session that is not eligible starts the flow at the entry step against a new
anonymous session, matching existing behavior (`sessionMayAnswer` in
[`flow.go`](../../apps/api/internal/service/flow.go)):

- **Another user is requested:** `login_hint` specifies a different user than
  the session owner, or the request includes `prompt=select_account` or
  `prompt=create`.
- **The session or user is invalid:** Either the session or its associated
  user is inactive.
- **User schema mismatch:** The session's user does not belong to the flow
  definition's user schema. `createFlow` with `session_id` rejects sessions whose user falls outside the schema
  ([#2049](https://github.com/zitadel/nextgen/issues/2049)).
- **Non-login purpose:** The page requests `register` or any purpose other
  than `login`.
- **Client identity not assured:** If the client's identity is not assured,
  the user is routed to a standard sign-in page so they can see which client
  is requesting authentication.

An authorization request with `prompt=none` asks the server to answer without
displaying anything to the user, so such a request never displays a step.
When the session's proof is sufficient, the server answers from the session,
whereas when the proof is insufficient, the server redirects back to the
client with `login_required` rather than displaying the
`authentication_requirements` step
([ADR 097 §4.2](097-authentication-requirements.md#42-step-up-and-reauthentication-sensitive-actions)).

Requests with `prompt=login` or `max_age` are not among the fallback
conditions above. A session whose checks are older than the request allows
still belongs to the right user, and only its proof is insufficient. The flow
therefore starts on the `authentication_requirements` step for the existing
session, and `required_factors` lists every check the user must
repeat
([ADR 097 A.4](097-authentication-requirements.md#a4-sensitive-action),
case 2).

**Required checks in a link flow.** A passkey enrollment link substitutes only
for the checks the user cannot perform on their own, so `required_factors`
still enforces any remaining checks
([ADR 097 §4.3](097-authentication-requirements.md#43-first-enrollment),
rules 1 and 4):

| Link user's enrolled methods | Displayed on step prior to enrollment |
| --- | --- |
| Password only | Password prompt |
| A passkey only | Passkey check |
| A passkey and a password | Passkey check, and the password prompt unless the passkey check has user verification |
| External sign-in only | Identity provider sign-in |
| No enrolled methods | Nothing (proceeds directly to enrollment) |

A link flow completes only after the enrollment. On a release without
`mfa_enabled`, the password alone completes the attempt, and the step still
displays `passkey_register` afterwards.

A passkey that the user has lost is still enrolled, so it stays in
`required_factors` and the step asks for it. The administrator removes the
lost passkey before issuing the link
([#3484](https://github.com/zitadel/nextgen/issues/3484)).

Because the link is issued for one specific user, any external sign-in that
returns a different user than the link's target user is rejected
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

The sole exception is a flow for a known user, which begins directly on the
`authentication_requirements` step and bypasses all flow-definition steps
([§3](#3-a-flow-for-a-known-user)). In shipped login definitions, every step
under the `login` purpose collects an identifier, a password, or a passkey.
Because a known-user flow already has the identifier, the
`authentication_requirements` step directly shows the password or passkey
prompt as needed.

### 5. A user who can complete no method

After a completed check, a user can be left with no method to complete. This
happens when `required_factors` is empty while the attempt is incomplete, and
the enrollment cannot succeed, so the `passkey_register` action is not
displayed either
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

Because a known user is required to reach this step
([§1](#1-the-engine-provides-the-step-for-the-missing-checks)), this outcome
occurs only after a completed check, preventing a caller with only an
identifier from learning which methods an account has
([ADR 097 §4.2, "Refused requests"](097-authentication-requirements.md#42-step-up-and-reauthentication-sensitive-actions)).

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
consent only upon reaching a terminal step (`completeFlow` in
[`completion.go`](../../apps/api/internal/flowengine/completion.go)), and
`authentication_requirements` defers that terminal step until the attempt is
complete ([§1](#1-the-engine-provides-the-step-for-the-missing-checks)), users
are prompted for consent only after all required checks succeed. Consequently,
a user who cannot complete any method
([§5](#5-a-user-who-can-complete-no-method)) is never asked for consent.
Known-user flows follow the same sequence: once the attempt is complete, the
flow displays `consent` if required by the client before redirecting
([§3](#3-a-flow-for-a-known-user)).

Sessions that already hold sufficient proof but still require client consent
remain unaffected; those flows continue to start at the entry step as they do
today
([ADR 081, Amendment (2026-12-02)](081-customer-hosted-login-and-oidc-provider.md#amendment-2026-12-02-85-what-a-request-asks-of-the-sign-in)).

**Events.** This ADR introduces no new events. The engine consumes the policy
evaluations the server already performs for the attempt, which are recorded as
policy decision events
([ADR 097 §1](097-authentication-requirements.md#evaluation-triggers-and-timing),
[ADR 093](093-policy-decision-events.md)). Likewise, any flow terminating in a
redirect with `unmet_authentication_requirements`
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
  without modifying their flow structure ([§7](#7-release-validation)).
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
- **Release validation is simplified:** The path-based release validation rule
  from ADR 097
  ([§2](097-authentication-requirements.md#2-policy-configuration),
  [§4.1](097-authentication-requirements.md#41-sign-in-and-session-reuse),
  rule 2) is removed, dropping the requirement for static passkey actions in
  login and register flows ([§7](#7-release-validation)).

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
  an existing session skips the identifier step, preventing another person
  from signing in directly from that step. Native multi-account selection
  depends on the reserved `account_choice` step
  ([ADR 081 §11](081-customer-hosted-login-and-oidc-provider.md#11-consent-and-account-choice-are-flow-steps),
  [#3620](https://github.com/zitadel/nextgen/issues/3620)), which is not yet
  built.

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
3. **Checks before an enrollment in `required_factors`.** A session flow and
   a link flow ask for a check before the enrollment
   ([#3483](https://github.com/zitadel/nextgen/issues/3483),
   [#3511](https://github.com/zitadel/nextgen/issues/3511)), and
   [#3753](https://github.com/zitadel/nextgen/issues/3753) returns an empty
   list in both cases. The list has to hold these checks for the step to
   display them ([§2](#2-what-the-step-displays)).

## Documentation impact

- **ADR 097:** The appendix names the `authentication_requirements` step and
  links to this ADR. The rule on flow definitions in §2 and §4.1 is updated
  when [§7](#7-release-validation) is implemented.
- **ADR 081:** The §8.5 amendment states that `prompt=login` and a `max_age`
  the session does not meet sign the person in again. With
  [§3](#3-a-flow-for-a-known-user), the flow starts on the
  `authentication_requirements` step for the session.
- **Flow-definition schema:** The description of reserved step names in
  [`flow-definition-step.yaml`](../../apps/api/api/openapi/components/flows/flow-definition-step.yaml)
  and in the meta-schema of `@zitadel/config` gains
  `authentication_requirements`.
- **Policies:** The policies README of `@zitadel/config`, the policies page of
  the docs site and the CLI's `SKILL.md` state that the default login flow
  cannot be deployed with `mfa_enabled`. They change with
  [§7](#7-release-validation).
- **Flows:** The flows README of `@zitadel/config` describes the step and its
  text keys.

