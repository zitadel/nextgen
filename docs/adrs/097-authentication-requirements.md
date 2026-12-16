# ADR 097: Authentication Requirements

> **Status:** Draft  
> **Date:** 2026-11-17  
> **Context:** [#3166](https://github.com/zitadel/nextgen/issues/3166) and
> [#3202](https://github.com/zitadel/nextgen/issues/3202)  
> **Related:** [ADR 010](010-session-auth-attempt-check-model.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 037](037-token-lifecycle.md),
> [ADR 038](038-user-credential-migration-and-recovery.md),
> [ADR 053](053-cross-project-principals.md),
> [ADR 066](066-operation-policies.md),
> [ADR 072](072-session-idle-and-absolute-lifetime.md),
> [ADR 078](078-abuse-prevention-in-layers.md),
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md),
> [ADR 085](085-which-release-serves-a-request.md)

This ADR proposes how a customer states which authentication a project requires
from its users and how the server enforces it.

## Context

Customers do not all need the same authentication from their users. They might
need multi-factor authentication (MFA) from every user of a project, only from
the administrators of their app, or let their users sign in with a password and
ask them to verify again before a sensitive action, such as updating payment
details.

All of these cases require reading the requirement, comparing it against the
user's completed checks, and prompting only for the checks that are missing.

This ADR proposes one unified model covering project-wide MFA and stricter or
fresh authentication requested by an app (such as for administrators or
sensitive actions). Policies scoped to subsets of users (e.g., a team or role)
are out of scope; [#3166](https://github.com/zitadel/nextgen/issues/3166) defers
finer applicability to a later slice.

## Terminology

| Term                       | Definition                                                                                                                                                                                                                                                                                              |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Method**                 | A way to authenticate (e.g., password, passkey, TOTP code).                                                                                                                                                                                                                                             |
| **Enroll**                 | Adding a method to a user's account for future authentication.                                                                                                                                                                                                                                          |
| **Factor type**            | What a method proves: something the user knows, has, or is.                                                                                                                                                                                                                                             |
| **User verification (UV)** | Authenticator verification via PIN or biometric ([WebAuthn](https://www.w3.org/TR/webauthn-3/#user-verification)), reported in the assertion's UV flag.                                                                                                                                                 |
| **Policy**                 | A project's `authentication` and `factor_enrollment` policies, which hold the settings in this ADR ([ADR 066](066-operation-policies.md), [§2](#2-policy-configuration)), deployed with a release.                                                                                                      |
| **Check**                  | A single completed verification in a session: a completed method, external sign-in, or recovery check.                                                                                                                                                                                                  |
| **Proof**                  | The checks completed in a session, each with its completion timestamp.                                                                                                                                                                                                                                  |
| **Requirement**            | What the proof must satisfy, defined by policy and optionally tightened by a request.                                                                                                                                                                                                                   |
| **Attempt**                | A series of challenges to complete checks. Completing an attempt creates a session or appends checks to an existing one ([ADR 010](010-session-auth-attempt-check-model.md)).                                                                                                                           |
| **App**                    | The customer's application, including any backend API that consumes tokens. An app that hosts the login calls the session API directly ([ADR 081](081-customer-hosted-login-and-oidc-provider.md#1-the-customers-app-hosts-the-login)), while an OIDC/OAuth client app uses the authorization endpoint. |

## Proposal

### 1. Model

The server compares the active requirement against the proof in the user's
session. If the proof satisfies the requirement, the user proceeds without a
prompt. Otherwise, the server prompts only for the missing checks.

Each method proves a fixed factor type.

- **Knowledge:** Password.
- **Possession:** TOTP code, SMS code, email code, passkey.
- **Passkey with UV:** Counts as **two** factor types only when the UV flag is
  set: possession, and knowledge (a PIN) or inherence (a biometric). The UV flag
  does not say which of the two was used, and no `acr` value requires a
  biometric. When the user schema enables no method of another factor type, such
  as a password, the server sets `user_verification` to `required`, because a
  passkey without user verification cannot meet `mfa_enabled` for any user of
  that schema.
- **No same-type stacking:** Two possession methods (e.g., TOTP + SMS, or an
  email code + TOTP) count as one factor type and do not satisfy `mfa_enabled`
  ([#3166](https://github.com/zitadel/nextgen/issues/3166)).
- **Non-factor checks:** Recovery checks and external sign-ins count as no
  factor type, except as defined in [§4.4](#44-account-recovery) and
  [§4.5](#45-external-sign-in).

A requirement has four properties. The policy sets the baseline for every
session in the project; a request can tighten the first three properties for a
single action but never weaken them, so the stricter value of each property
applies. Only the policy sets the recent check.

The table shows the policy setting and the request parameter for each property.

| Property            | What the proof has to show                                                  | Setting in the policy         | Parameter in a request |
| ------------------- | --------------------------------------------------------------------------- | ----------------------------- | ---------------------- |
| Strength            | At least two different factor types                                         | `mfa_enabled`                 | `acr_values`           |
| Phishing resistance | A method that a fake login page cannot capture and reuse                    | `phishing_resistance_enabled` | `acr_values`           |
| Age                 | Every check that counts toward the requirement is within a limit in seconds | `max_age_seconds`             | `max_age`              |
| Recent check        | A qualifying check is within a limit in seconds                             | `recent_check_seconds`        | None                   |

The `acr_values` parameter takes the following values. Each has the same meaning
in every project:

| Value                     | The proof shows                                                                                  | Defined by                                                                                          |
| ------------------------- | ------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------- |
| `urn:zitadel:loa:2fa:any` | At least two different factor types                                                              | This ADR                                                                                            |
| `urn:zitadel:loa:1fa:phr` | A phishing-resistant method                                                                      | This ADR                                                                                            |
| `urn:zitadel:loa:2fa:phr` | At least two different factor types and a phishing-resistant method                              | This ADR                                                                                            |
| `phr`                     | The same as `urn:zitadel:loa:1fa:phr`. A request that sends `phr` gets `phr` in the `acr` claim. | [OpenID Connect EAP ACR Values §2](https://openid.net/specs/openid-connect-eap-acr-values-1_0.html) |

- **Combining strength and phishing resistance:** A request requiring both sends
  `urn:zitadel:loa:2fa:phr`. Sending the other two values as separate
  space-delimited values does not require both, because OpenID Connect treats
  multiple `acr_values` as an ordered preference list and returns only one in
  the token's `acr` claim
  ([OpenID Connect Core §3.1.2.1](https://openid.net/specs/openid-connect-core-1_0.html#AuthRequest)).
- **Age applies to every required check:** Under `mfa_enabled` with a 5-minute
  limit, a 2-hour-old password verification must be repeated even if the TOTP
  code is 1 minute old.
- **A recent check preserves older checks:** Only one check needs to be within
  the limit, and it must be a qualifying check. Under `mfa_enabled` with a
  `recent_check_seconds` of 5 minutes, a user whose password and TOTP code are
  both 2 hours old only needs to enter a new TOTP code; the 2-hour-old password
  still counts.

Which check qualifies depends on the requirement in force. The table names a
requirement by its policy setting, whether the policy or a request sets it:

| Requirement in force                                    | Qualifying check                                                                                                                     |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| Neither `mfa_enabled` nor `phishing_resistance_enabled` | Any method that completes a sign-in, including a password or an external sign-in                                                     |
| `mfa_enabled`                                           | Any method except a password; a passkey with user verification, or without it when the checks of the same attempt meet `mfa_enabled` |
| `phishing_resistance_enabled`                           | A passkey                                                                                                                            |
| `mfa_enabled` and `phishing_resistance_enabled`         | A passkey with user verification, or without it when the checks of the same attempt meet `mfa_enabled`                               |

- A recovery check never qualifies
- An external sign-in:
  - qualifies when neither `mfa_enabled` nor `phishing_resistance_enabled`
    applies and its `auth_time` is within the limit
    ([§4.5](#45-external-sign-in), rule 4)
  - qualifies under `mfa_enabled` or `phishing_resistance_enabled` when its
    connection is trusted and its provider reports it
    ([§4.5](#45-external-sign-in), rules 2 and 3)
- For a passkey under `mfa_enabled`, the server sets `user_verification` to
  `preferred` and reads the UV flag of the response. With the flag set, the
  passkey qualifies. Without it, the passkey qualifies only when the checks
  completed in the same attempt meet `mfa_enabled` together, such as a password
  and the passkey. The server does not set `required` here, except in the case
  under "Passkey with UV" above. With `required`, a browser does not send the
  request to an authenticator that has no PIN or biometric, such as an older
  security key, so no response reaches the server, and that user cannot complete
  the check, even together with a password.

#### Evaluation Triggers and Timing

The following table shows the situations in which the server makes the
comparison and the requirement that it compares in each situation. The server
evaluates a policy in an operation, and the template of the policy lists the
rules of each operation ([ADR 066](066-operation-policies.md#amendment-2026-12-07-a-policy-is-named-after-what-it-configures),
[§5](#5-policy-templates)).

| Situation             | Trigger                                                                                                                                          | Requirement evaluated                                                                                                                                                                       |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Sign-in**           | User initiates sign-in.                                                                                                                          | All rules of the `authentication` policy, in `auth.attempt.hand_off` ([§4.1](#41-sign-in-and-session-reuse))                                                                                |
| **Session reuse**     | An app sends an authorization request or starts an attempt for a user who has a session, such as when the user opens another app in the project. | All rules of the `authentication` policy, in `auth.attempt.hand_off` ([§4.1](#41-sign-in-and-session-reuse))                                                                                |
| **Token refresh**     | App refreshes a token.                                                                                                                           | The `mfa` and `phishing_resistance` rules of the `authentication` policy, in `token.refresh` ([§4.1](#41-sign-in-and-session-reuse))                                                        |
| **Session read**      | App that hosts the login reads the session (`getSession`).                                                                                       | The `mfa` and `phishing_resistance` rules of the `authentication` policy, in `session.read` ([§4.1](#41-sign-in-and-session-reuse))                                                         |
| **Sensitive action**  | App sends `acr_values`, `max_age`, or both.                                                                                                      | All rules of the `authentication` policy, in `auth.attempt.hand_off`, and the request, whichever is stricter ([§4.2](#42-step-up-and-reauthentication-sensitive-actions))                   |
| **Method management** | User's session requests a change to their own methods.                                                                                           | The built-in rules for a method change, all rules of the `authentication` policy and, in `auth.factor.enroll`, the `factor_enrollment` policy ([§4.6](#46-changing-authentication-methods)) |

A token refresh, a session read and method management work differently from the
other situations, and a policy update changes the result for existing sessions
and for issued enrollment links.

- **Token refresh and session read:** Both are requests on an existing session
  and have no attempt, so the user cannot complete a check. The server
  evaluates the `mfa` and `phishing_resistance` rules, which
  are the rules that the template lists for `token.refresh` and `session.read`
  ([§5](#5-policy-templates)), and refuses the request when a rule fails. The
  template does not list `max_age_seconds` and `recent_check_seconds` for these
  two operations, for the reason in [§4.1](#41-sign-in-and-session-reuse).
- **Method management:** Adding a method is an enrollment, so the
  `factor_enrollment` policy applies as well.
- **Update of the `authentication` policy:**
  [ADR 066](066-operation-policies.md#change-impact) asks each policy to define
  how an update affects existing state. This ADR decides that an updated
  `authentication` policy applies to existing sessions. The server
  evaluates all four rules at the next session reuse, and `mfa` and
  `phishing_resistance` at the next token refresh or session read
  ([§4.1](#41-sign-in-and-session-reuse)).
- **Update of the `factor_enrollment` policy:** An updated `first_enrollment`
  applies at the next enrollment, and enrolled methods stay as they are. The
  server compares the age of an enrollment link when the user enrolls, so a
  shorter `factor_enrollment_link_seconds` also shortens the links that an
  administrator has already issued. When a release removes
  `factor_enrollment_link_seconds`, the server does not accept a link that an
  administrator issued earlier, because the server issues no authorization
  without the setting ([§4.3](#43-first-enrollment), rule 3).

- **When the server evaluates:** At attempt creation, to find the missing
  checks, after each completed check, to update the list, and at completion, to
  enforce the requirement.
- **Record of the evaluation:** The server records each evaluation of the
  `authentication` policy as an event, with the operation, the policy revision
  and the rules that failed ([ADR 093](093-policy-decision-events.md)). A
  refused token refresh or session read is therefore recorded as an evaluation
  in `token.refresh` or `session.read`. The server compares a request value
  outside the template ([§5](#5-policy-templates)), so it records a request
  value that is not met in the same way. An administrator can then see why a
  user was asked for a further check.
- **Age at completion:** A check's age is measured when the attempt completes.
  Because an attempt can stay open for 15 minutes, a session check that was
  within the limit when the attempt was created may exceed it before completion
  and need to be repeated. This applies to the max age limit and recent check
  limits.
- **Release pinning:** An attempt stays pinned to the release under which it was
  created, so every evaluation of the attempt uses that release's policy even if
  a newer release deploys in between
  ([#3202](https://github.com/zitadel/nextgen/issues/3202)). A session is not
  pinned, so a new attempt on the session, a token refresh and a session read
  use the policy of the serving release
  ([§4.1](#41-sign-in-and-session-reuse)).

[§6](#6-examples) has an example for each situation.

#### Supported Features

The table shows how the model handles each feature from
[#3166](https://github.com/zitadel/nextgen/issues/3166). What it does not cover
yet is listed under [Open questions](#open-questions).

| Feature                | How the model handles it                                                                                                                                                                                        |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mandatory MFA**      | Policy sets `mfa_enabled`; every sign-in is evaluated against it.                                                                                                                                               |
| **Step-up**            | Proof lacks a factor type or phishing-resistant method; apps trigger it via `acr_values` ([§1](#1-model)).                                                                                                      |
| **Reauthentication**   | Proof is too old; the user repeats any checks exceeding the age limit, or completes a single fresh check when only a recent check applies.                                                                      |
| **Conditional MFA**    | App evaluates custom conditions (e.g., a stricter workspace) and sends `acr_values` when they apply.                                                                                                            |
| **Adaptive MFA**       | The app or an external service assesses risk, such as an unfamiliar device. The app sends `acr_values` to step up, or blocks the attempt on rejection.                                                          |
| **Ongoing evaluation** | Server compares the policy on every session reuse, and its `mfa_enabled` and `phishing_resistance_enabled` settings on every token refresh and session read. Apps send a new request when circumstances change. |

### 2. Policy Configuration

A requirement says what the proof must show, such as two different factor types.
It does not list methods. The methods a user can use come from the user schema
(`x-auth-methods`), so enabling a new method requires no policy change.
Enrollment and sign-in read from the same schema, so they agree on which methods
a user can use. Enrolling a method does not remove an existing sign-in option,
because the server compares the proof with the requirement and not with a list
of methods ([#3166](https://github.com/zitadel/nextgen/issues/3166)).

A policy is named after what it configures, and more than one operation can
evaluate it ([ADR 066](066-operation-policies.md#amendment-2026-12-07-a-policy-is-named-after-what-it-configures)).
The settings are in two policies, `authentication` and `factor_enrollment`, and
both are deployed with a release.

The `authentication` policy sets the requirement that every session in the
project has to satisfy. The server evaluates the policy before an attempt
completes, on a token refresh and on a session read. The following policy file
is an example.

```json
{
  "$schema": "../meta/policy.json",
  "policy": "authentication",
  "config": {
    "mfa_enabled": true,
    "phishing_resistance_enabled": true,
    "max_age_seconds": 43200,
    "recent_check_seconds": 3600
  }
}
```

The `factor_enrollment` policy sets whether a user needs an administrator to
enroll the first method of a factor type, and how long an enrollment link is
valid. The server evaluates the policy before a user enrolls a method. The one
operation of the policy, `auth.factor.enroll`, covers every method, as
`auth.check` covers every factor
([ADR 066](066-operation-policies.md#naming-an-operation)).

```json
{
  "$schema": "../meta/policy.json",
  "policy": "factor_enrollment",
  "config": {
    "first_enrollment": "admin",
    "factor_enrollment_link_seconds": 86400
  }
}
```

The table shows the meaning of each setting. The templates of both policies are
in [§5](#5-policy-templates).

| Setting                          | Policy              | Type    | Meaning                                                                                                                                                                             |
| -------------------------------- | ------------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mfa_enabled`                    | `authentication`    | boolean | Proof must contain at least two different factor types.                                                                                                                             |
| `phishing_resistance_enabled`    | `authentication`    | boolean | Proof must include a method a fake login page cannot capture and replay (passkeys qualify; password + TOTP does not).                                                               |
| `max_age_seconds`                | `authentication`    | integer | Maximum age for every check needed to satisfy the requirement.                                                                                                                      |
| `recent_check_seconds`           | `authentication`    | integer | Maximum age of the newest qualifying check ([§1](#1-model)). Older checks remain valid (up to `max_age_seconds`, if set). Must be smaller than `max_age_seconds` when both are set. |
| `first_enrollment`               | `factor_enrollment` | enum    | Whether a user needs an administrator to enroll the first method of a factor type ([§4.3](#43-first-enrollment)).                                                                   |
| `factor_enrollment_link_seconds` | `factor_enrollment` | integer | How long the link of an admin-authorized enrollment is valid after an administrator issues it ([§4.3](#43-first-enrollment), rule 3).                                               |

The following rules apply to the settings:

1. **No server defaults:** Omitted settings are not evaluated
   ([ADR 066](066-operation-policies.md#no-server-defaults)).
2. **Release-bound with built-in minimum:** Requests use the serving release's
   policy; if none exists, no policy applies
   ([ADR 066](066-operation-policies.md#amendment-2026-10-30-a-policy-comes-only-from-a-release),
   [ADR 085](085-which-release-serves-a-request.md)). Regardless, the server
   enforces a built-in minimum of one completed method, and an identifier alone
   never completes an attempt (`IsCompleted` in
   `internal/domain/auth_attempt.go`). The rules for enrolling and changing a
   method ([§4.3](#43-first-enrollment), [§4.5](#45-external-sign-in) rule 5,
   [§4.6](#46-changing-authentication-methods)) are built in as well and are not
   policy settings. A method added by someone who holds a user's credential
   keeps working after the user changes that credential, so these rules protect
   the account and do not grade the project's choice of sign-in strength.
3. **Project-wide scope:** Applies to all users and apps in the release until
   [ADR 066's audience mechanism](066-operation-policies.md#applicability) is
   decided.
4. **Independent flags:** `mfa_enabled` and `phishing_resistance_enabled` do not
   imply each other. A passkey without user verification is phishing-resistant
   but proves only one factor type, so a policy that requires MFA with a
   phishing-resistant method needs both settings.
5. **Minimal proof subset:** Not every session check is needed. A UV passkey
   satisfies `mfa_enabled` alone, making an older password check in the same
   session irrelevant.
6. **Checks of the current attempt:** A check that the user completes in the
   current attempt always meets the age limit and the recent check of that
   attempt, however long the attempt stays open. Without this rule no check
   could meet `max_age=0` or `prompt=login`
   ([OpenID Connect Core §3.1.2.1](https://openid.net/specs/openid-connect-core-1_0.html#AuthRequest);
   see [Risks](#risks)). An external sign-in is the exception, because the
   server uses the `auth_time` that the provider returns as the time of the
   check, and the provider can return a user from an older session without a
   prompt ([§4.5](#45-external-sign-in), rule 4).

Release validation checks the two policies and rejects the release in the
following cases.

| Case                                                                                                                                                                                                                                             | Reason                                                                                         |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- |
| A user schema that enables a sign-in method cannot satisfy the policy, such as password-only under `mfa_enabled` ([§4.1](#41-sign-in-and-session-reuse))                                                                                         | No user of that schema could sign in                                                           |
| A flow definition of such a schema has a `login` or `register` purpose in which no path from the entry step offers the methods that the policy needs, such as the default login flow under `mfa_enabled` ([§4.1](#41-sign-in-and-session-reuse)) | No user could complete a sign-in or a registration in that flow definition                     |
| `mfa_enabled` or `phishing_resistance_enabled` is set and the release has no `first_enrollment` ([§4.3](#43-first-enrollment))                                                                                                                   | The release requires a method, and no setting states who may enroll the method                 |
| `recent_check_seconds` is not smaller than `max_age_seconds`                                                                                                                                                                                     | The recent check would have no effect, and swapped values make every user repeat every check   |
| `first_enrollment` is `admin` and `factor_enrollment_link_seconds` is not set ([§4.3](#43-first-enrollment))                                                                                                                                     | No administrator could issue an authorization, so a user without a method could not enroll one |

### 3. Determining `required_factors`

An attempt returns `required_factors`, the list of methods that the user can
complete next. After each completed method, the server re-evaluates and returns
an updated list until the attempt is `completed`. `required_factors` already
exists in the session API, described as the methods the policy requires to
complete the attempt
(`api/openapi/endpoints/auth_attempts/auth-attempt-response.yaml`). The server
returns an empty list on every attempt today (`IsCompleted` in
`internal/domain/auth_attempt.go`), so the new meaning does not break a client.

What the list holds depends on whether the user has completed a check:

- **Before the first check:** Schema-enabled methods that can initiate sign-in
  (password, passkey, external sign-in). In flows, the schema comes from the
  flow definition, keeping the list identical for every identifier.
- **After a check (or for signed-in users):** Enrolled methods the user still
  needs to complete, depending on what the proof is missing:
  - **Missing factor type or phishing-resistant method:** Included if enrolled;
    otherwise, the user must enroll a method ([§4.3](#43-first-enrollment)).
  - **Unmet age limit or recent check:** Included if enrolled so the user can
    repeat it; otherwise, the server refuses the attempt
    ([§4.2](#42-step-up-and-reauthentication-sensitive-actions)). This only
    affects users relying solely on an external provider that omits `auth_time`
    ([§4.5](#45-external-sign-in)).

#### Anti-Enumeration Rules

A caller with only an email address must not be able to infer an account's
enrolled methods:

- **Uniform pre-check responses:** Identical for every user. Passkey challenges
  omit credential IDs; once a user is identified, only that user's passkeys are
  accepted. After a completed check, a passkey challenge lists the user's
  credential IDs. A passkey that is not discoverable, such as a security key
  registered as a second factor in v4, responds only to a challenge that
  includes its credential ID, so it works once another check, such as the
  password check, is completed.
- **No standalone codes:** TOTP codes and SMS codes are accepted only after
  another check (e.g., password or a recovery check). A recovery check can be
  the first check of an attempt, as when the user has forgotten the password or
  has lost every method ([§4.4](#44-account-recovery)). Failed checks are
  rate-limited per user and method as defined in
  [ADR 078](078-abuse-prevention-in-layers.md#3-layer-2-guards-are-built-in-and-always-on).
- **Uniform failures:** Checking an unenrolled method (e.g., password or TOTP)
  returns the same error and takes the constant time as an incorrect credential.

### 4. How Requirements Apply

#### 4.1 Sign-In and Session Reuse

At sign-in, the server evaluates proof against the policy and requires missing
methods before completion:

1. **Universal enforcement:** Applies identically to flows, session API
   attempts, authorization requests, and custom login pages built on them.
2. **Release validation:** A release has one policy and can have several user
   schemas and several flow definitions, so the server validates each of them
   against the policy ([#3202](https://github.com/zitadel/nextgen/issues/3202)).
   - **User schema:** A release is rejected if any user schema cannot satisfy
     the policy (e.g., password-only under `mfa_enabled`), and the error
     identifies the schema. One schema that cannot satisfy the policy rejects
     the release, even when the other schemas of the release can.
   - **Schema without a sign-in method:** A schema that enables no sign-in
     method is not validated, because its users do not sign in. For example, a
     machine schema that authenticates by client credentials does not block an
     `mfa_enabled` policy for human users.
   - **Flow definition:** A release is rejected if a flow definition of a
     validated schema has a `login` or `register` purpose in which no path from
     the entry step offers the methods that the policy needs, such as a passkey
     step under `phishing_resistance_enabled`. The error identifies the flow
     definition and the purpose. Every flow definition of the release is
     validated, because an app can start any of them by name. A flow definition
     that passes can still refuse a user at runtime (rule 3), because the
     validation does not show which methods a user has enrolled or which path a
     user takes.
   - **Not validated:** A flow of another purpose, such as `reauth`, and a user
     who was created under an earlier revision of a schema. The release pins one
     revision of each schema, so the validation does not show which methods such
     a user has enrolled. The runtime safeguard (rule 3) and forced enrollment
     (rule 4) apply in both cases.
3. **Runtime safeguard:** Sign-in never completes without sufficient proof, even
   if release validation missed an issue
   ([#3202](https://github.com/zitadel/nextgen/issues/3202)).
4. **Forced enrollment:** Users who cannot satisfy `mfa_enabled` or
   `phishing_resistance_enabled` with enrolled methods must enroll before
   sign-in finishes ([§4.3](#43-first-enrollment)).
5. **Project administrators:** Customer project admins are platform project
   users ([ADR 053](053-cross-project-principals.md)), so their sign-ins follow
   the operator-deployed platform policy, not the customer's policy. A customer
   can still require MFA for the administrators of its own app, because that app
   sends `acr_values`
   ([§4.2](#42-step-up-and-reauthentication-sensitive-actions)).

**Session reuse and policy updates:**

- When an app sends an authorization request or starts an attempt for a user who
  has a session, such as when the user opens another app in the project, the
  server compares the session with the serving release's policy
  ([#3202](https://github.com/zitadel/nextgen/issues/3202)). Missing checks, or
  checks older than `max_age_seconds` or `recent_check_seconds`, are completed
  in the same session without signing the user out.
- A session answers an authorization request without a sign-in
  ([ADR 081 §8](081-customer-hosted-login-and-oidc-provider.md#8-how-an-authorization-request-reaches-the-login-page))
  only when the session meets the `authentication` policy. Otherwise the login
  page starts a flow for the session, and the user completes the missing checks
  in its attempt.
- A proof is valid for as long as its session exists. When the session expires,
  the proof ends with it, and the user completes every required check at the
  next sign-in. Extending a session does not refresh a check, because a check
  keeps its `verified_at`
  ([ADR 072 §5](072-session-idle-and-absolute-lifetime.md#5-freshness-stays-with-the-factors)).
  A new check in the session is added to the proof and restarts the session's
  lifetime. Without `max_age_seconds`, the session's lifetime is therefore the
  only limit on the age of a proof.
- A policy update applies to existing sessions. The server compares a session
  with the serving release's policy when an app refreshes a token and when an
  app that hosts the login reads the session (`getSession`). A session that no
  longer satisfies `mfa_enabled` or `phishing_resistance_enabled` does not get a
  new token and cannot be read. The user is not signed out. The server asks only
  for the missing checks, and the checks already in the session still count. A
  user who has to enroll a method first completes a check in the same attempt
  ([§4.3](#43-first-enrollment), rule 1).
  - **Token refresh:** The server refuses with `invalid_grant`
    ([RFC 6749 §5.2](https://www.rfc-editor.org/rfc/rfc6749#section-5.2)). The
    app starts a new authorization request. An access token issued earlier stays
    valid until it expires
    ([ADR 037](037-token-lifecycle.md#revocation-propagation--invalidation-semantics)).
  - **Session read:** The server refuses with
    `att.unmet_authentication_requirements`. The app starts a new attempt for
    the session (`POST /auth_attempts` with `session_id`).
- On a token refresh and a session read the server does not compare
  `max_age_seconds` or `recent_check_seconds`. A session stops satisfying
  `mfa_enabled` or `phishing_resistance_enabled` only after a policy update, so
  a refused refresh interrupts the user once. A session exceeds an age limit as
  time passes, so a comparison on every refresh would interrupt every user each
  time `recent_check_seconds` elapses. The server therefore compares the two
  limits at a sign-in and at a session reuse. An app that needs a limit for a
  sensitive action sends `max_age` in its request
  ([§4.2](#42-step-up-and-reauthentication-sensitive-actions)).

The sequence diagrams for a sign-in, a session reuse and a token refresh are
in the [appendix](#appendix-sequence-diagrams).

#### 4.2 Step-Up and Reauthentication (Sensitive Actions)

Because the server does not know which app actions are sensitive, the app sends
`acr_values`, `max_age`, or both via:

- **Session API:** `acr_values` and `max_age` fields on `POST /auth_attempts`
  (alongside `session_id` and `session_token`).
- **OIDC / OAuth:** `acr_values` and `max_age` on the authorization request
  ([RFC 9470](https://www.rfc-editor.org/rfc/rfc9470)).

The following rules apply to the values:

- The values of `acr_values` are listed in [§1](#1-model) and have identical
  meaning across all projects.
- Multiple `acr_values` are alternatives in preference order
  ([RFC 9470](https://www.rfc-editor.org/rfc/rfc9470)); the server selects the
  first value the user can meet with enrolled methods (e.g., for
  `urn:zitadel:loa:1fa:phr urn:zitadel:loa:2fa:any`, a user without a passkey
  falls back to the second value).
- `acr_values` and `max_age` can be combined. `max_age=0` and `prompt=login` are
  equivalent
  ([OpenID Connect Core §3.1.2.1](https://openid.net/specs/openid-connect-core-1_0.html#AuthRequest)).
  With either, the user completes the required checks again in the same session.
- A request cannot ask for a recent check because OpenID Connect does not
  define a parameter for it. The server compares the policy's
  `recent_check_seconds` on the request, as it does at session reuse. If the
  newest qualifying check is older than that limit, the user completes one
  fresh check while older checks remain in the proof.

**Refused requests:** The server refuses a request if:

1. `acr_values` contains no supported value.
2. The user schema cannot satisfy any requested value (refused only **after** a
   completed check).
3. The user must enroll the first method of a factor type to satisfy any value,
   but `first_enrollment` is `admin` (refused only **after** a completed check
   to prevent enumeration; under `first_enrollment: none`, or when the release
   does not set `first_enrollment`, the user enrolls in-flow).
4. No enrolled method can satisfy the requested age limit or the policy's
   recent check (refused only **after** a completed check). This only affects
   users relying
   solely on an external provider that omits `auth_time`; they cannot enroll a
   method themselves either ([§4.5](#45-external-sign-in), rule 5), so they need
   admin-authorized enrollment.

**Error codes:** `unmet_authentication_requirements` for OIDC/OAuth
([spec](https://openid.net/specs/openid-connect-unmet-authentication-requirements-1_0.html))
and `att.unmet_authentication_requirements` for the session API. OpenID Connect
Core allows a server to issue a token with a weaker `acr`. The server refuses
instead, as [RFC 9470 §5](https://www.rfc-editor.org/rfc/rfc9470#section-5)
recommends for access tokens. With `prompt=none`, insufficient proof returns
`login_required`
([OpenID Connect Core §3.1.2.6](https://openid.net/specs/openid-connect-core-1_0.html#AuthError)).

**Reporting the result:**

- **OIDC / OAuth tokens:** Access tokens (and ID tokens for OIDC) include `acr`,
  `amr`, and `auth_time`. A token refresh does not change
  their values, because the user does not authenticate again.
  [RFC 9470 §6.1](https://www.rfc-editor.org/rfc/rfc9470#section-6.1) states
  this for an access token, and
  [OpenID Connect Core §12.2](https://openid.net/specs/openid-connect-core-1_0.html#RefreshTokenResponse)
  requires it for `auth_time` in an ID token.
  - `acr`: First value from `acr_values` satisfied by the proof (omitted if
    `acr_values` was not requested).
  - `amr`: The methods of the checks that `auth_time` is computed from, with the
    values in the table. The table has no value for an external sign-in, a
    recovery check, or an email code ([Open question 5](#open-questions)), so
    `amr` does not list these checks. The token has no `amr` claim when none of
    the user's checks has a value.

    | Value | Check                                                        | Defined by                                                                                          |
    | ----- | ------------------------------------------------------------ | --------------------------------------------------------------------------------------------------- |
    | `pwd` | Password                                                     | [RFC 8176 §2](https://www.rfc-editor.org/rfc/rfc8176#section-2)                                     |
    | `otp` | TOTP code                                                    | [RFC 8176 §2](https://www.rfc-editor.org/rfc/rfc8176#section-2)                                     |
    | `sms` | SMS code                                                     | [RFC 8176 §2](https://www.rfc-editor.org/rfc/rfc8176#section-2)                                     |
    | `pop` | Passkey                                                      | [OpenID Connect EAP ACR Values §3](https://openid.net/specs/openid-connect-eap-acr-values-1_0.html) |
    | `mfa` | Added when the listed checks show two different factor types | [RFC 8176 §2](https://www.rfc-editor.org/rfc/rfc8176#section-2)                                     |

  - `auth_time`: The time from which the user's checks satisfy the requirement.
    A combination of checks is as old as its oldest check, and if several
    combinations satisfy the requirement, the server reports the most recent
    one. For example, under `mfa_enabled`, a 2-hour-old password with a
    1-minute-old TOTP code is 2 hours old, while a 5-minute-old UV passkey
    satisfies `mfa_enabled` alone, so `auth_time` is 5 minutes ago. Without a
    policy or `acr_values`, `auth_time` is the time of the newest check
    ([§2](#2-policy-configuration)).

  `auth_time` is omitted when its check is an external sign-in without
  `auth_time` ([§4.5](#45-external-sign-in)). The token does not carry
  the time of the recent check, because only the server compares
  `recent_check_seconds`.

- **Mandatory app validation:** The app/API must verify `acr` and compare
  `auth_time` against its own `max_age` before allowing the action.
  - **ID token:** The app checks the claims per
    [OpenID Connect Core §3.1.3.7](https://openid.net/specs/openid-connect-core-1_0.html#IDTokenValidation).
  - **Access token:** The API checks the claims per
    [RFC 9470 §6](https://www.rfc-editor.org/rfc/rfc9470#section-6).
  - **Missing claim:** A missing claim counts as not satisfied.
  - **Recent check:** A fresh check for `recent_check_seconds` does not change
    `auth_time`, because the older checks still count.
  - **Insufficient proof:** The API returns `insufficient_user_authentication`
    so the app initiates a new request
    ([RFC 9470](https://www.rfc-editor.org/rfc/rfc9470)).
- **Session API:** The response of the exchange of a completed attempt
  (`exchangeHandoff`) contains the session, its `session_token` and
  `auth_time`. The server computes `auth_time` for the policy and the request of
  that attempt, by the same rule as the token claim. The app that hosts the
  login compares it with its own `max_age`, as an OIDC app does with a token.

  The following response is for an attempt that sent
  `urn:zitadel:loa:2fa:any`, with the session shortened to its factors:

  ```json
  {
    "session": {
      "session_id": "sess_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C",
      "factors": [
        { "method": "password", "verified_at": "2026-11-30T09:00:00Z" },
        { "method": "totp", "verified_at": "2026-11-30T10:59:00Z" }
      ],
      "assurance_levels": ["urn:zitadel:loa:2fa:any"]
    },
    "session_token": "stok_abc123def456",
    "auth_time": "2026-11-30T09:00:00Z"
  }
  ```

  A session read (`getSession`) returns the session only, with `factors`
  (each verified check with `verified_at`, plus `user_verified` for passkeys)
  and `assurance_levels` (which `acr` values of [§1](#1-model) are met). A
  read has no request to compute `auth_time` for. An app
  that needs it for a sensitive action starts an attempt for the session,
  and an attempt that needs no new check completes without a prompt for the
  user.

- **User-facing message:** The login page or the app tells the user why a check
  is needed or why it cannot be completed. The server returns `required_factors`
  for the first case and an error code for the second.

The sequence diagram for a sensitive action is in the
[appendix](#appendix-sequence-diagrams).

#### 4.3 First Enrollment

Users who cannot meet `mfa_enabled` or `phishing_resistance_enabled` with their
enrolled methods or a trusted external sign-in ([§4.5](#45-external-sign-in),
rules 2 and 3) must enroll a method before sign-in completes, such as a user who
has only a password under `phishing_resistance_enabled`. Enrollment is protected
against account takeover via stolen credentials through the following rules:

1. Before enrolling a method, existing users must complete at least one check in
   the same attempt, and the checks must meet the policy. A user who has
   enrolled methods of both factor types, such as a password and TOTP, completes
   a check of each type, even when the policy does not require `mfa_enabled`.
   Older session checks do not count.
   - **Adding a passkey when the user has one:** The user must verify with a
     passkey using user verification; a password and an SMS code are not enough
     ([#3202](https://github.com/zitadel/nextgen/issues/3202)). A user whose
     passkey has no user verification needs admin-authorized enrollment for it.
   - **Lost passkey:** The user follows [§4.4](#44-account-recovery) (see
     [Risks](#risks)).
   - **After enrollment:** The new method counts toward the requirement in the
     same attempt, and a passkey counts as two factor types only if its
     registration has the UV flag set.
2. No prior check is required when enrolling during account creation.
3. Users with no method and no external sign-in cannot self-enroll under any
   policy (or without one). An administrator never adds a method for a user
   directly. The administrator issues a single-use, time-limited, user-bound
   authorization, and the user enrolls the method themselves
   ([#3202](https://github.com/zitadel/nextgen/issues/3202)).
   - **Delivery:** The server returns the authorization in the API response as a
     link to the project's login page, and the administrator delivers the link
     to the user, as `createInvitation` does for its link.
   - **Lifetime:** The link is valid for `factor_enrollment_link_seconds`
     ([§2](#2-policy-configuration)) after the administrator issues the link.
     The server has no default for `factor_enrollment_link_seconds`, so the
     server issues no authorization when the release does not set
     `factor_enrollment_link_seconds`, and does not accept a link that an
     administrator issued under an earlier release
     ([Open question 8](#open-questions)).
   - **Permission:** Which permission issues the authorization is open
     ([Open question 6](#open-questions)).
4. An administrator can issue an authorization (rule 3) to a user who has other
   methods as well ([§4.4](#44-account-recovery), `first_enrollment: admin`).
   The authorization then stands in only for the checks of rule 1 that the user
   cannot complete, so the user still completes the others.

**The `first_enrollment` policy setting** governs the enrollment of a user's
first method of a factor type, such as the first passkey of a user who has only
a password:

| Value   | Requirement before enrollment                                                                                                             |
| ------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `none`  | No extra step. The customer accepts the risk that a holder of the user's sole credential can enroll a method.                             |
| `admin` | No self-enrollment of the first method of a factor type. The customer verifies the user out-of-band and uses admin-authorized enrollment. |

**Rules:**

1. A release setting `mfa_enabled` or `phishing_resistance_enabled` without
   `first_enrollment` is rejected, because the release then requires a method
   and no setting states who may enroll the method. The server does not choose a
   value itself.
2. A release that sets neither `mfa_enabled` nor `phishing_resistance_enabled`
   can leave `first_enrollment` unset. Self-enrollment is then not restricted,
   as under `none`.
3. Also applies when `acr_values` triggers enrollment.
4. Does not apply during registration.
5. The `factor_enrollment` template lists only currently supported values;
   future options (e.g., verified email/phone codes) can be added without
   breaking deployed policies ([ADR 066](066-operation-policies.md#instance)).

#### 4.4 Account Recovery

When a user loses a method or forgets their password, they can complete a
**recovery check** via a recovery route: a recovery code, or a code or link sent
to a verified email address
([ADR 038](038-user-credential-migration-and-recovery.md#4-account-recovery),
[NIST SP 800-63B-4 §4.2.1](https://pages.nist.gov/800-63-4/sp800-63b.html#account-recovery-methods)).
The following rules apply:

1. A recovery check does not count as a factor type (password + recovery code
   does not satisfy `mfa_enabled`), which prevents the use of a recovery code as
   a standing second factor
   ([#3166](https://github.com/zitadel/nextgen/issues/3166)).
2. A recovery check substitutes for the lost method's check, allowing the user
   to enroll a replacement in the same attempt. Together with the user's other
   checks, it must satisfy the policy and cover both factor types if the user
   has both enrolled
   ([NIST SP 800-63B-4 §4.2.2.2](https://pages.nist.gov/800-63-4/sp800-63b.html#recovery-at-aal2)).
   - **Lost passkey and TOTP:** A user who loses both a passkey and TOTP can
     replace the passkey using their password and a recovery check, without
     needing a TOTP code.
   - **Forgotten password:** A forgotten password is a lost method. A user with
     a password and TOTP sets a new password with a TOTP code and a recovery
     check.
   - **Different route:** The recovery check must use a different route than the
     user's other check. A code or link sent by email does not combine with an
     email code, because access to the mailbox alone would then be enough to set
     a new password. A user whose other method is an email code uses a recovery
     code, or needs admin-authorized enrollment (rule 5).
3. A user who cannot verify another method completes two recovery checks by
   different routes, such as a recovery code and a code sent by email
   ([NIST SP 800-63B-4 §4.2.2.2](https://pages.nist.gov/800-63-4/sp800-63b.html#recovery-at-aal2)).
   One recovery check is enough for a user whose only method is a password
   ([NIST SP 800-63B-4 §4.2.2.1](https://pages.nist.gov/800-63-4/sp800-63b.html#recovery-without-identity-proofing)).
4. Enrolling the replacement counts as a check of that method, allowing sign-in
   to complete (under `phishing_resistance_enabled`, the replacement must be a
   passkey) ([#3202](https://github.com/zitadel/nextgen/issues/3202)).
5. A user who cannot complete the recovery checks of rules 2 and 3 needs
   admin-authorized enrollment
   ([#3202](https://github.com/zitadel/nextgen/issues/3202)).

#### 4.5 External Sign-In

A sign-in through an external identity provider is recorded as one check because
the provider decides which methods the user completes. It is evaluated via three
values (supplied as OIDC ID token claims):

- `amr`: Methods completed at the provider, e.g., `pwd`, `otp`, `mfa`
  ([RFC 8176](https://www.rfc-editor.org/rfc/rfc8176)).
- `acr`: The level of authentication the provider reports, in the provider's own
  values
  ([OpenID Connect Core §2](https://openid.net/specs/openid-connect-core-1_0.html#IDToken)).
- `auth_time`: Authentication timestamp at the provider
  ([OpenID Connect Core §2](https://openid.net/specs/openid-connect-core-1_0.html#IDToken)).

**Rules:**

1. By default, an external sign-in does not count as a factor type (external
   sign-in + TOTP does not satisfy `mfa_enabled`), because the server does not
   know what the provider checked
   ([#3166](https://github.com/zitadel/nextgen/issues/3166)). The exceptions are
   a trusted connection whose provider reports MFA (rule 2) or returns an
   accepted `acr` value (rule 3).
2. A connection marked trusted in the connection document satisfies
   `mfa_enabled` when its provider reports MFA; otherwise it counts as no factor
   type ([#3166](https://github.com/zitadel/nextgen/issues/3166)). The provider
   reports MFA when `amr` contains `mfa`, or when `acr` is a value that the
   connection document accepts for `urn:zitadel:loa:2fa:any` or
   `urn:zitadel:loa:2fa:phr` (rule 7).
3. A trusted connection satisfies `phishing_resistance_enabled` when `acr` is a
   value that the connection document accepts for `urn:zitadel:loa:1fa:phr` or
   `urn:zitadel:loa:2fa:phr` (rule 7). `amr` cannot report it, because it has no
   phishing-resistant value
   ([RFC 8176](https://www.rfc-editor.org/rfc/rfc8176)). Otherwise the user
   completes a passkey in Zitadel.
4. The age of this check is based on the provider's `auth_time` and not on the
   time the user returned, because a provider can return a user from an older
   session without a prompt.
   - **Asking the provider:** When an age limit applies, the server forwards
     `max_age` to the provider, requiring the provider to return `auth_time`
     ([OpenID Connect Core §2](https://openid.net/specs/openid-connect-core-1_0.html#IDToken)).
     This applies to both the age limit and the recent check.
   - **Recent check under a trusted connection:** An external sign-in is a
     single check, so satisfying a recent check requires signing in again at the
     provider. A Zitadel method that qualifies ([§1](#1-model)) also satisfies
     the recent check, such as a TOTP code or a passkey with user verification,
     and the earlier external sign-in still counts toward `mfa_enabled`.
   - **`auth_time` later than the user's return:** A sign-in at the provider
     cannot be later than the user's return to Zitadel. When the provider's
     `auth_time` is later, the server uses the time the user returned, so a
     wrong value cannot extend a limit.
   - **Missing or old `auth_time`:** An external sign-in without `auth_time`, or
     with an `auth_time` that is older than the limit, does not meet an age
     limit or a recent check, so the user completes a method in Zitadel. This
     also applies to a trusted connection, because trust covers what the
     provider reports about its methods and not the time of the sign-in.
   - **`auth_time` in the current attempt:** An `auth_time` after the attempt
     started (allowing a small clock-skew window) is within the limit of that
     attempt.
5. For an enrollment or a method change, the server sends `max_age=0`, so a
   provider that supports it asks the user to authenticate again. The external
   sign-in counts only when the returned `auth_time` is after the attempt
   started (rule 4). Otherwise the user completes another method or needs
   admin-authorized enrollment. This applies also under
   `first_enrollment: none`.
6. The rules depend on the three values, not on the ID token, so a connection of
   another protocol can supply them in another way. A plain OAuth connection has
   no ID token and supplies none of them. It therefore cannot be trusted, does
   not count as a factor type, fails age limits and recent checks, and does not
   count for an enrollment or a method change (rule 5). The user completes the
   required methods in Zitadel.

7. For each `acr` value of [§1](#1-model), the connection document of a trusted
   connection can hold the authorize parameter that asks its provider for it
   and the provider's `acr` values that prove it. Each provider defines its own
   parameter and values, so the server has no built-in ones. The server sends
   the parameter of the value that the policy and the request require together,
   and no parameter when they require none. A provider can ignore the parameter,
   so the server counts only what the provider returns (rules 2 and 3).

#### 4.6 Changing Authentication Methods

A signed-in user can add a method, remove a method, change their password, or
create a set of recovery codes
([ADR 038](038-user-credential-migration-and-recovery.md#recovery-codes)). A
change of this kind decides who can sign in to the account later, so a session
alone does not permit it. The change runs inside an attempt on the user's
session, and the following rules apply to it:

1. Before the change, the user must complete at least one fresh check in the
   same attempt (older session checks do not count), also when the project has
   no policy. The checks must meet the policy. A user who has enrolled methods
   of both factor types, such as a password and TOTP, completes a check of each
   type, even when the policy does not require `mfa_enabled`.
   - A passkey with user verification is required to add another passkey
     ([#3202](https://github.com/zitadel/nextgen/issues/3202)) and to remove one
     (rule 5).
   - Other changes, such as a new password or a new TOTP method, do not require
     a passkey. A user who has a password and TOTP completes the checks with
     those two methods or with a passkey with user verification.
   - Users who have only an external sign-in sign in through the provider again
     ([§4.5](#45-external-sign-in), rule 5).
   - Implemented for a password change and a first password (`PUT /projects/{project_id}/users/me/password`):
     the attempt named by `auth_attempt_id` must hold a verified check of each
     enrolled factor type (the password when the user has one, a passkey, a linked
     identity provider), each no older than the window and the attempt's start.
     Each type is required on its own, so a passkey does not stand in for the
     password. A passkey registered inside the attempt is not a check of a
     passkey the user had before, so it proves nothing. A passkey the user's
     schema turns off, and a link to a provider the schema or the release does
     not offer, are not enrolled for this rule, because the user cannot prove
     them. A user with no password who holds such a passkey or link, and has no
     enrolled factor the release offers, is refused, because nothing in the
     request can prove it. A user with no factor at all sets a first password on
     a recent sign-in alone. TOTP has no check type yet, so a
     TOTP enrolment is not required until one exists. Every proof that does not
     hold, whether a check is missing or the attempt is unusable, answers
     `409` with `att.unmet_authentication_requirements`, its details naming the
     `reason` and the `missing_factors`; a refusal about the sign-in itself, such
     as a session too old for a first password, stays `user.sign_in_required`.

2. Requests to add/remove that arrive before these checks are complete are
   refused.
3. Recovery checks cannot authorize method changes, except for replacing a lost
   method under [Account Recovery](#44-account-recovery).
4. Enrolling the first method of a factor type follows `first_enrollment`,
   preventing users refused under
   `acr_values=urn:zitadel:loa:1fa:phr` from bypassing the refusal
   via account settings. When the release does not set `first_enrollment`, the
   user enrolls the first method of a factor type without an administrator, as
   under `none`, both during a sign-in and in account settings. Rule 1 still
   applies.
5. Removing a passkey requires verifying with _another_ passkey, and users with
   only one passkey need an administrator
   ([#3202](https://github.com/zitadel/nextgen/issues/3202),
   [Open question 1](#open-questions)).
6. Changing or removing a method ends all other sessions of the user, whichever
   methods they used. The session in which the user makes the change stays.
   Adding a method leaves every session as it is. A change of this kind is a
   security event
   ([ADR 037](037-token-lifecycle.md#revocation-propagation--invalidation-semantics)):
   an ended session loses its session token at once and its refresh tokens are
   revoked. An access token cannot be revoked and expires at the end of its
   lifetime.
7. Enrolling a method during registration requires no prior check because the
   account is created in the same attempt.
8. The server records each authorization ([§4.3](#43-first-enrollment), rule
   3), each method change, and each resulting session revocation as an event,
   with who performed it and when
   ([ADR-048](048-wide-events-internal-audit-primitive.md)).

### 5. Policy Templates

The following template is for the `authentication` policy
([ADR 066](066-operation-policies.md#template)).

```json
{
  "policy": "authentication",
  "operations": {
    "auth.attempt.hand_off": [
      "mfa",
      "phishing_resistance",
      "max_age_seconds",
      "recent_check_seconds"
    ],
    "token.refresh": ["mfa", "phishing_resistance"],
    "session.read": ["mfa", "phishing_resistance"]
  },
  "config": {
    "mfa_enabled": { "type": "boolean" },
    "phishing_resistance_enabled": { "type": "boolean" },
    "max_age_seconds": { "type": "integer", "minimum": 0 },
    "recent_check_seconds": { "type": "integer", "minimum": 0 }
  },
  "config_rules": [
    {
      "name": "recent_check_below_max_age",
      "expression": "config.recent_check_seconds < config.max_age_seconds"
    }
  ],
  "context": {
    "proof": {
      "factor_types": "int",
      "phishing_resistant": "bool",
      "oldest_counted_check_age_seconds": "int",
      "newest_qualifying_check_age_seconds": "int"
    }
  },
  "rules": [
    {
      "name": "mfa",
      "expression": "!config.mfa_enabled || proof.factor_types >= 2"
    },
    {
      "name": "phishing_resistance",
      "expression": "!config.phishing_resistance_enabled || proof.phishing_resistant"
    },
    {
      "name": "max_age_seconds",
      "expression": "proof.oldest_counted_check_age_seconds <= config.max_age_seconds"
    },
    {
      "name": "recent_check_seconds",
      "expression": "proof.newest_qualifying_check_age_seconds <= config.recent_check_seconds"
    }
  ]
}
```

An operation evaluates only the rules that the template lists for it under
`operations`, and passes only the context values that those rules read
([ADR 066](066-operation-policies.md#amendment-2026-12-07-a-policy-is-named-after-what-it-configures)).
A token refresh and a session read therefore pass `proof.factor_types` and
`proof.phishing_resistant` and no age.

The table shows how the server derives each context value.

| Context value                               | Derivation                                                                                                                                                                                                                                                                                |
| ------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `proof.factor_types`                        | Number of different factor types in the proof. A sign-in through a trusted connection whose provider reports MFA counts as two ([§4.5](#45-external-sign-in), rule 2)                                                                                                                     |
| `proof.phishing_resistant`                  | The proof includes a phishing-resistant method, or a sign-in through a trusted connection whose provider returns an `acr` value that the connection document accepts as phishing-resistant ([§4.5](#45-external-sign-in), rule 3)                                                         |
| `proof.oldest_counted_check_age_seconds`    | 0 when `auth_time` is after the start of the current attempt ([§2](#2-policy-configuration), rule 6), with the clock-skew window of [§4.5](#45-external-sign-in) rule 4 for an external sign-in. Otherwise now − `auth_time` ([§4.2](#42-step-up-and-reauthentication-sensitive-actions)) |
| `proof.newest_qualifying_check_age_seconds` | 0 when the newest qualifying check is after the start of the current attempt ([§2](#2-policy-configuration), rule 6), with the clock-skew window of [§4.5](#45-external-sign-in) rule 4 for an external sign-in. Otherwise now − the time of the check ([§1](#1-model))                   |

An age rule needs a number also when the proof has no `auth_time` or no check
with a time, so the server derives the age in another way.

- **No check with a time:** The proof has no check yet, the check is an
  external sign-in without `auth_time`, or the proof has no qualifying check.
  The server passes the largest integer as the age, so the rule fails and the
  user completes a method ([§4.5](#45-external-sign-in), rule 4).
- **Requirement not satisfied yet:** `auth_time` exists only when the checks
  satisfy the requirement. Until then, the server takes the time of the oldest
  check in the proof that counts toward the requirement in place of
  `auth_time`. `proof.oldest_counted_check_age_seconds` is therefore also 0
  when that check is after the start of the current attempt
  ([§2](#2-policy-configuration), rule 6).

The `auth.attempt.hand_off` operation uses the result of an evaluation as
follows.

- **Decision:** A policy decision is `allow` or `deny`, and a `deny` reports the
  rules that failed ([ADR 066](066-operation-policies.md#decisions)). The policy
  does not say what happens after a failed rule. The operation decides whether
  it keeps the attempt open or refuses the request.
- **After a check:** The server evaluates the rules after each completed check
  and before the attempt completes. A failed rule does not end the attempt when
  the user can complete a method that satisfies the rule. The server refuses the
  request in the other cases, and for a request with `prompt=none`
  ([§4.2](#42-step-up-and-reauthentication-sensitive-actions), "Refused
  requests"). The failed rule shows which part of the proof is missing, such as
  a second factor type for `mfa` or a recent check for
  `recent_check_seconds`, and `required_factors` lists the user's enrolled
  methods that can supply that part ([§3](#3-determining-required_factors)).
- **Before the first check:** `required_factors` does not depend on the rules.
- **Request values:** The server compares the `acr_values` and `max_age` of a
  request with the same context values, and the stricter of the policy setting
  and the request value applies ([§1](#1-model)). The server makes this
  comparison outside the template, because a template rule reads only a policy
  setting. A request value that is not met has the same effect on
  `required_factors` as a failed template rule.

The `token.refresh` and `session.read` operations refuse the request when a
rule fails, because neither has an attempt in which the user could complete a
method ([§4.1](#41-sign-in-and-session-reuse)).

The following template is for the `factor_enrollment` policy.

```json
{
  "policy": "factor_enrollment",
  "operations": {
    "auth.factor.enroll": ["first_enrollment", "factor_enrollment_link_seconds"]
  },
  "config": {
    "first_enrollment": { "type": "string", "enum": ["none", "admin"] },
    "factor_enrollment_link_seconds": { "type": "integer", "minimum": 1 }
  },
  "context": {
    "registration": "bool",
    "first_method_of_factor_type": "bool",
    "admin_authorized": "bool",
    "authorization_age_seconds": "int"
  },
  "rules": [
    {
      "name": "first_enrollment",
      "expression": "config.first_enrollment != 'admin' || registration || !first_method_of_factor_type || admin_authorized"
    },
    {
      "name": "factor_enrollment_link_seconds",
      "expression": "!admin_authorized || authorization_age_seconds <= config.factor_enrollment_link_seconds"
    }
  ]
}
```

The table shows how the server derives each context value.

| Context value                 | Derivation                                                                                                                                                         |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `registration`                | The attempt creates the account                                                                                                                                    |
| `first_method_of_factor_type` | The user has no enrolled method of the new method's factor type                                                                                                    |
| `admin_authorized`            | The attempt uses an admin-authorized enrollment link                                                                                                               |
| `authorization_age_seconds`   | now − time the administrator issued the link. 0 when the attempt has no link, because the attempt is then not admin-authorized and the rule passes without the age |

The built-in enrollment rules ([§4.3](#43-first-enrollment),
[§4.6](#46-changing-authentication-methods)) are not in the template because
they apply without a policy. The `auth.factor.enroll` operation refuses the
enrollment when one of the two rules fails, because the user cannot satisfy
either rule with another check. The
`factor_enrollment_link_seconds` rule is off when the release does not set
`factor_enrollment_link_seconds`, so the server refuses a link outside the
template in that case ([§4.3](#43-first-enrollment), rule 3).

### 6. Examples

The examples follow one user through the situations of
[§1](#evaluation-triggers-and-timing). The user has a password and TOTP, and
the project deploys the following two policies, with an age limit of 12 hours
and a recent check of 1 hour.

```json
{
  "policy": "authentication",
  "config": {
    "mfa_enabled": true,
    "max_age_seconds": 43200,
    "recent_check_seconds": 3600
  }
}
```

```json
{
  "policy": "factor_enrollment",
  "config": {
    "first_enrollment": "none"
  }
}
```

For each situation, the table shows the rules that the server evaluates and the
result for the user.

| Situation                                                              | Age of the password and TOTP checks | Rules the server evaluates                                                                                                                                                          | Result                                                                                                                                                                                                                                                             |
| ---------------------------------------------------------------------- | ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Sign-in                                                                | No checks yet                       | All rules of `authentication`                                                                                                                                                       | The user enters the password and a TOTP code.                                                                                                                                                                                                                      |
| Session reuse                                                          | 30 minutes                          | All rules of `authentication`                                                                                                                                                       | Every rule passes, and the user is not prompted.                                                                                                                                                                                                                   |
| Session reuse                                                          | 2 hours                             | All rules of `authentication`                                                                                                                                                       | `recent_check_seconds` fails. The user enters a new TOTP code, and the password check still counts.                                                                                                                                                                |
| Session reuse                                                          | 13 hours                            | All rules of `authentication`                                                                                                                                                       | `max_age_seconds` and `recent_check_seconds` fail. The user enters the password and a new TOTP code.                                                                                                                                                               |
| Token refresh                                                          | 13 hours                            | `mfa`, `phishing_resistance`                                                                                                                                                        | The session satisfies `mfa_enabled`, and the app gets a new token.                                                                                                                                                                                                 |
| Session read                                                           | 13 hours                            | `mfa`, `phishing_resistance`                                                                                                                                                        | The session satisfies `mfa_enabled`, and the app reads the session.                                                                                                                                                                                                |
| Token refresh after a release adds `phishing_resistance_enabled: true` | 30 minutes                          | `mfa`, `phishing_resistance`                                                                                                                                                        | The session does not satisfy `phishing_resistance_enabled`. The server refuses the refresh with `invalid_grant`.                                                                                                                                                   |
| Sensitive action, the app sends `max_age=300`                          | 30 minutes                          | <ul><li>All rules of `authentication`</li><li>The server also compares `max_age`</li></ul>                                                                                          | Every rule passes, but the checks are older than `max_age`. The user enters the password and a new TOTP code.                                                                                                                                                      |
| Sensitive action, the app sends `acr_values=urn:zitadel:loa:1fa:phr`   | 30 minutes                          | <ul><li>The built-in rules for an enrollment</li><li>All rules of `authentication`</li><li>All rules of `factor_enrollment`</li><li>The server also compares `acr_values`</li></ul> | Every rule passes, but the proof has no phishing-resistant method and the user has no passkey. The user enters the password and a TOTP code in the same attempt ([§4.3](#43-first-enrollment), rule 1) and enrolls a passkey, and the passkey satisfies the value. |
| Method management, the user adds a passkey                             | 30 minutes                          | <ul><li>The built-in rules for a method change</li><li>All rules of `authentication`</li><li>All rules of `factor_enrollment`</li></ul>                                             | The user enters the password and a TOTP code in the same attempt ([§4.6](#46-changing-authentication-methods), rule 1) and enrolls the passkey.                                                                                                                    |

## Risks

1. **Age limits shorter than attempt lifetime:** A check completed during an
   attempt counts as within that attempt's age limit
   ([§2](#2-policy-configuration)), and an attempt can stay open for 15 minutes.
   With a 60-second limit, a user can enter a password, complete the second
   check 14 minutes later, and the server accepts the password. The token still
   carries the password's time in `auth_time`, so an app that needs the limit to
   hold exactly must compare `auth_time` with its own limit
   ([§4.2](#42-step-up-and-reauthentication-sensitive-actions)). The same
   applies to the policy's recent check. Only the server compares it, so a check
   can be up to 15 minutes older than `recent_check_seconds` when the attempt
   completes.
2. **Enrollment is the weakest link:** Proof of `mfa_enabled` or
   `phishing_resistance_enabled` confirms which methods were used, not who
   enrolled them.
   - _Via recovery:_ Someone with a user's password and recovery code can enroll
     their own passkey and subsequently satisfy `mfa_enabled` and
     `phishing_resistance_enabled`, also under `first_enrollment: admin`
     ([§4.4](#44-account-recovery)).
   - _Via recovery checks alone:_ Someone with a user's recovery code and access
     to their mailbox can enroll their own method without any method of the
     user. For a user whose only method is a password, the recovery code alone
     is enough ([§4.4](#44-account-recovery), rule 3).
   - _Via `first_enrollment: none`:_ Someone with a stolen sole credential
     (e.g., phished password) can enroll their own passkey and take over the
     account even under `phishing_resistance_enabled`
     ([§4.3](#43-first-enrollment)). The same holds when the release does not
     set `first_enrollment` and an app sends `urn:zitadel:loa:1fa:phr`.
   - _Via `first_enrollment: admin`:_ Self-enrollment of the first method of a
     factor type is closed, so the security of that enrollment depends on the
     customer's out-of-band identity verification and on the administrator. For
     a user who has no other method, whoever holds the authorization can enroll
     a passkey, including the administrator who issued it. The same holds for a
     user whose only other method is a password while an administrator can set
     it ([Open question 3](#open-questions)). The event record of who authorized
     it is the only control.
   - _Via a method change:_ A passkey is required only to add or remove a
     passkey ([§4.6](#46-changing-authentication-methods)). A password and a
     TOTP code therefore permit other changes to an account that has a passkey,
     such as adding an SMS method. A policy with `phishing_resistance_enabled`
     prevents this.

## Open Questions

1. **Removed or lost methods:**
   Is a lost method removed when its replacement is enrolled after recovery? Can
   a user with one passkey and another method remove that passkey after
   verifying with it, without an admin?
2. **What an external sign-in counts for:** A trusted connection counts toward
   `mfa_enabled` only when its provider reports MFA
   ([§4.5](#45-external-sign-in), rule 2). Zitadel v4 has two settings that
   this ADR does not cover, and a v4 project that uses one of them cannot move
   to a policy with `mfa_enabled` before the question is answered:
   - **"Force MFA":** v4 treats an external sign-in followed by a TOTP code,
     an SMS code, an email code, or a security key in Zitadel as MFA. Should a
     connection count its sign-in as one factor type, based on a single `amr`
     value from the provider (e.g., `pwd`) or on a setting in the connection
     document ([#3166](https://github.com/zitadel/nextgen/issues/3166))?
   - **"Force MFA for local users only":** v4 does not ask for MFA after an
     external sign-in. Should a connection document be able to state that its
     sign-in satisfies `mfa_enabled` when the provider reports neither `amr` nor
     `acr`?
3. **Admin password setting:** `setUserPassword` currently requires only
   `user.write`, letting admins set a known password. Should admins retain this
   capability?
4. **Initial `required_factors` without a flow:** Session API attempts have no
   flow definition, so the user schema is unknown until after the identifier is
   provided. Which methods should the initial list return in a multi-schema
   project?
5. **Email codes and magic links:**
   [ADR 038](038-user-credential-migration-and-recovery.md#magic-links-and-email-codes)
   defines both as methods and recovery routes. As a recovery route they follow
   [§4.4](#44-account-recovery). As a method, an email code counts as
   possession ([§1](#1-model)). Three points are open:
   - **Delivery:** When the app's server side calls the API with the project
     secret ([ADR 036](036-api-credential-planes.md#decision)), the server
     returns the code or the link in the response and the app sends it to the
     user, as `createInvitation` does for its link. When a browser calls the
     API with the publishable key, the response must not contain the code,
     because whoever entered the email address would receive it. How does the
     code reach the user in that case?
   - **`amr` value:**
     [RFC 8176 §2](https://www.rfc-editor.org/rfc/rfc8176#section-2) has no
     value for a code sent by email. Which value does the token report for an
     email code?
   - **NIST:**
     [NIST SP 800-63B-4 §3.1.3.1](https://pages.nist.gov/800-63-4/sp800-63b.html#ooba)
     says: "Email SHALL NOT be used for out-of-band authentication". Should a
     later `acr` value exclude an email code for a customer who has to follow
     NIST?
6. **Admin-authorized enrollment:** Which permission issues the authorization,
   since `user.write` is too broad (Gap 8)?
   [#3202](https://github.com/zitadel/nextgen/issues/3202) also leaves open
   what the administrator checks before authorizing.
7. **Proof for a single action:** A fresh check sets `auth_time` for the
   session and not for the action that the app asked it for. Until the limit
   passes, the session meets `max_age` for every sensitive action of the app,
   and so does anyone who holds a stolen session. Should the server issue a
   proof for a particular action? Such a proof is valid for that action, is
   accepted once, and does not change `auth_time`. How would the app ask for
   it? Examples are `authorization_details` on the authorization request
   ([RFC 9396](https://www.rfc-editor.org/rfc/rfc9396)) and a single-use
   token. A method change in Zitadel already needs a check in the same attempt
   ([§4.6](#46-changing-authentication-methods)) and could be its first use.
8. **Default lifetime of an enrollment link:** `factor_enrollment_link_seconds`
   has no server default
   ([ADR 066](066-operation-policies.md#no-server-defaults)). An administrator
   therefore cannot issue an authorization in a project whose release does not
   set `factor_enrollment_link_seconds`, including a project with no policy. The
   enrollment rules apply in a project with no policy too
   ([§2](#2-policy-configuration), rule 2), so a user who lost every passkey
   stays locked out until the customer deploys a policy with
   `factor_enrollment_link_seconds`. Should the server use a default lifetime
   when `factor_enrollment_link_seconds` is absent, as an invitation link has 72
   hours?
9. **Base rules without a policy:** The server enforces some rules in every
   project, also with `mfa_enabled: false` and with no policy
   ([§2](#2-policy-configuration), rule 2). A rule belongs in the base when the
   rule protects the account itself, not the strength of the sign-in. Are the
   following two rules base rules?
   - **External sign-in before an enrollment:** An external sign-in counts for
     an enrollment only when the `auth_time` is after the attempt started
     ([§4.5](#45-external-sign-in), rule 5). Does the rule also apply in a
     project that sets neither `mfa_enabled` nor `phishing_resistance_enabled`?
   - **Standalone codes:** A TOTP code or an SMS code is accepted only after
     another check ([§3](#anti-enumeration-rules), "No standalone codes"). Can
     a project allow a TOTP code or an SMS code as the first check?

## Gaps in the server today

1. **Enrollment without a verified credential.** The server does not check the
   proof before it enrolls a passkey for an existing user
   (`PreparePasskeyRegistrationChallenge` in `internal/domain/auth_attempt.go`).
   A flow definition with the `login` purpose can offer `passkey_register` on
   the step after the identifier step. In a test of that flow through
   `POST /flows`, a caller who submitted only the email of an existing user
   enrolled a passkey for that user, and the flow completed with a handoff
   token. The shipped flow definitions offer `passkey_register` only on the
   sign-up step.
2. **No recovery check.** The server has storage for recovery codes
   (`internal/domain/user_recover_codes.go`), but it does not create a code, and
   it has no check type that verifies one. It has no check type for a code or
   link sent by email either, so neither recovery route of
   [§4.4](#44-account-recovery) exists.
3. **A passkey challenge returns the user's credential IDs after the identifier
   alone.** For a user who has a passkey, the challenge lists the credential IDs
   of the user's passkeys, and for a user without a passkey it lists no
   credential IDs (`buildChallenge` in `internal/service/auth_attempt.go`,
   `CreatePasskeyChallenge` in `internal/domain/user_passkey.go`). The attempt
   API and a flow both use this challenge.
4. **A challenge of every type is accepted at every point in an attempt.** The
   check on the challenge type is commented out (`PrepareChallenge` in
   `internal/domain/auth_attempt.go`), so the order of the checks is not
   restricted.
5. **No claims from a provider.** The server stores neither `amr`, `acr` nor
   `auth_time` on the check of an external sign-in (`AuthFactorSSO` in
   `internal/domain/auth_check_type_sso.go`), and it does not send `max_age` to
   a provider (`internal/idp`).
6. **The request parameters are not compared.** `POST /auth_attempts` has no
   `acr_values` and no `max_age` field. A flow stores the
   `acr` value that an authorization request asked for and does not read it
   (`RequestedACR` in `internal/domain/flow_state.go`). `assurance_levels` in
   the session is always empty (`internal/api/session.go`).
7. **No way for a user to change a method.** The API has no operation that
   removes a passkey, and `setUserPassword` requires `user.write`. A user can
   only add a passkey today, through an attempt. The storage layer can delete a
   passkey (`DeleteUserPasskey`), but nothing calls it.
8. **A caller with `user.write` can enroll a passkey for a user.**
   `createUserPasskeyRegistration` and `completeUserPasskeyRegistration` require
   only `user.write`, so the caller completes the registration without the
   user's involvement.
9. **A password check does less work for a user without a password.** The server
   rejects the check before it computes a hash when the user has no password,
   and after the hash when the password is wrong
   (`internal/service/auth_attempt.go`).

## Appendix: Sequence Diagrams

The diagrams show four of the situations of
[§1](#evaluation-triggers-and-timing) for an app that sends an authorization
request, with the login page of
[ADR 081](081-customer-hosted-login-and-oidc-provider.md) (§8 and §9).

An app that uses the session API makes the calls of the login page itself.
[A.5](#a5-session-api) shows them.

On the login page, the flow shows a step for each method that
`required_factors` lists. This ADR does not decide how a flow definition
provides the steps for a list.

### A.1 Sign-In

The following diagram shows a sign-in with methods in Zitadel under a policy
with `mfa_enabled: true`. Every sign-in starts with the same steps, and the
result of the first evaluation decides which of the four cases follows.

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant App as App
    participant UI as Login page
    participant API as Server
    participant Rel as Serving release<br/>(policies, user schema)
    participant Sess as Session<br/>(proof)

    User->>App: Start sign-in
    App->>API: Authorization request
    API-->>UI: Redirect to the login page
    UI->>API: Start the flow (POST /flows with auth_request_id)
    API->>API: Create the flow and its attempt, pinned to the serving release
    API-->>UI: Steps for the identifier and the methods in required_factors<br/>(password, passkey)
    User->>UI: Identifier, and a password or a passkey
    UI->>API: Submit the steps
    API->>Rel: Evaluate the authentication policy (auth.attempt.hand_off)
    Rel-->>API: Failed rules, or none

    alt Case 1: no rule fails (passkey with user verification)
        Note over API: No further step
    else Case 2: mfa fails, and the user has TOTP
        API-->>UI: Step for the method in required_factors (totp)
        User->>UI: TOTP code
        UI->>API: Submit the step
    else Case 3: mfa fails, no second method, first_enrollment is none
        API->>Rel: Evaluate the factor_enrollment policy (auth.factor.enroll)
        Rel-->>API: allow
        API-->>UI: Step for the passkey enrollment
        User->>UI: Enroll a passkey
        UI->>API: Submit the step. The enrollment counts as a check.
    else Case 4: mfa fails, no second method, first_enrollment is admin
        API->>Rel: Evaluate the factor_enrollment policy (auth.factor.enroll)
        Rel-->>API: deny
        API-->>UI: Redirect step with the error
        UI-->>App: Redirect with unmet_authentication_requirements
        Note over User,App: The sign-in stops here. An administrator issues<br/>an enrollment link for a new attempt.
    end

    opt Cases 1 to 3
        API->>Rel: Evaluate the authentication policy (auth.attempt.hand_off)
        Rel-->>API: No rule fails
        API-->>UI: Redirect step with the handoff and the code
        UI->>API: Exchange the handoff (POST /sessions/exchange)
        API->>Sess: Create the session with the completed checks
        UI-->>App: Redirect with the code
        App->>API: Token request with the code
        API-->>App: Tokens with amr and auth_time
    end
```

The table shows the user and the result of each case.

| Case | The user has                     | `first_enrollment` | Result                                                                                                                 |
| ---- | -------------------------------- | ------------------ | ---------------------------------------------------------------------------------------------------------------------- |
| 1    | A passkey with user verification | Not evaluated      | The passkey meets `mfa_enabled` alone ([§1](#1-model)).                                                                |
| 2    | A password and TOTP              | Not evaluated      | The user enters the password and a TOTP code.                                                                          |
| 3    | A password                       | `none`             | The user enters the password and enrolls a passkey during the sign-in ([§4.3](#43-first-enrollment)).                  |
| 4    | A password                       | `admin`            | The server refuses the sign-in, and the user needs admin-authorized enrollment ([§4.3](#43-first-enrollment), rule 4). |

### A.2 Session Reuse

The following diagram shows a session reuse for a user who has a password and
TOTP. The policy is the `authentication` policy of [§6](#6-examples), with
`mfa_enabled`, an age limit of 12 hours and a recent check of 1 hour. The age
of the checks in the session decides which of the three cases follows.

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant App as App
    participant UI as Login page
    participant API as Server
    participant Rel as Serving release<br/>(policies, user schema)
    participant Sess as Session<br/>(proof)

    User->>App: Open another app in the project
    App->>API: Authorization request
    API-->>UI: Redirect to the login page
    UI->>API: Start the flow (POST /flows with auth_request_id<br/>and the session cookie)
    API->>Sess: Read the completed checks
    API->>Rel: Evaluate the authentication policy<br/>(mfa, max_age_seconds, recent_check_seconds)
    Rel-->>API: Failed rules, or none

    alt Case 1: no rule fails (checks 30 minutes old)
        API-->>UI: Redirect step with the code for the existing session
        Note over User,API: The session answers the request.<br/>No prompt, no attempt and no handoff.
    else Case 2: recent_check_seconds fails (checks 2 hours old)
        API->>API: Create the flow and its attempt for the session
        API-->>UI: Step for the method in required_factors (totp)
        User->>UI: TOTP code
        UI->>API: Submit the step
    else Case 3: max_age_seconds and recent_check_seconds fail (checks 13 hours old)
        API->>API: Create the flow and its attempt for the session
        API-->>UI: Steps for the methods in required_factors (password, totp)
        User->>UI: Password and TOTP code
        UI->>API: Submit the steps
    end

    opt Cases 2 and 3
        API->>Rel: Evaluate the authentication policy (auth.attempt.hand_off)
        Rel-->>API: No rule fails
        API-->>UI: Redirect step with the handoff and the code
        UI->>API: Exchange the handoff (POST /sessions/exchange)
        API->>Sess: Add the new checks to the same session
    end

    UI-->>App: Redirect with the code
    App->>API: Token request with the code
    API-->>App: Tokens with amr and auth_time
```

The table shows the result of each case.

| Case | Age of the password and TOTP checks | Failed rules                                 | Result                                                                |
| ---- | ----------------------------------- | -------------------------------------------- | --------------------------------------------------------------------- |
| 1    | 30 minutes                          | None                                         | The user is not prompted.                                             |
| 2    | 2 hours                             | `recent_check_seconds`                       | The user enters a new TOTP code, and the password check still counts. |
| 3    | 13 hours                            | `max_age_seconds` and `recent_check_seconds` | The user enters the password and a new TOTP code.                     |

In every case the user stays signed in, and the session keeps its earlier
checks.

### A.3 Token Refresh

The following diagram shows a token refresh for the same user. A token refresh
has no attempt, so the server cannot prompt the user. The server either issues
the tokens or refuses the refresh.

```mermaid
sequenceDiagram
    autonumber
    participant App as App
    participant API as Server<br/>(token endpoint)
    participant Rel as Serving release<br/>(policy)
    participant Sess as Session<br/>(proof)

    App->>API: Token request with the refresh token
    API->>Sess: Read the completed checks
    API->>Rel: Evaluate the authentication policy (token.refresh)
    Rel-->>API: Failed rules, or none

    alt Case 1: no rule fails
        API-->>App: New tokens, with acr, amr and auth_time unchanged
    else Case 2: a rule fails after a policy update
        API-->>App: invalid_grant
        App->>API: New authorization request (session reuse)
        Note over App,Sess: The user is not signed out. In the session reuse, the user<br/>completes the missing checks or enrolls the missing method.
    end
```

The table shows the result of each case.

| Case | Policy of the serving release                           | Age of the password and TOTP checks | Result                                                                                                                                                                                                                                                                                                 |
| ---- | ------------------------------------------------------- | ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1    | The policy of [§6](#6-examples)                         | 13 hours                            | The session satisfies `mfa_enabled`, and the app gets new tokens. The age of the checks has no effect.                                                                                                                                                                                                 |
| 2    | A release has added `phishing_resistance_enabled: true` | 30 minutes                          | The session does not satisfy `phishing_resistance_enabled`. The server refuses with `invalid_grant`, and an access token issued earlier stays valid until it expires. In the session reuse, the user enters the password and a TOTP code and enrolls a passkey ([§4.3](#43-first-enrollment), rule 1). |

### A.4 Sensitive Action

The following diagram shows a sensitive action for a user who has a password
and TOTP and whose checks in the session are 30 minutes old. The policies are
the policies of [§6](#6-examples). The request of the app decides which of the
three cases follows.

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant App as App
    participant UI as Login page
    participant API as Server
    participant Rel as Serving release<br/>(policies, user schema)
    participant Sess as Session<br/>(proof)

    User->>App: Start a sensitive action
    App->>API: Authorization request (acr_values, max_age, or both)
    API-->>UI: Redirect to the login page
    UI->>API: Start the flow (POST /flows with auth_request_id<br/>and the session cookie)
    API->>Sess: Read the completed checks
    API->>Rel: Evaluate the authentication policy<br/>(mfa, max_age_seconds, recent_check_seconds)
    Rel-->>API: Failed rules, or none
    API->>API: Compare acr_values and max_age with the proof.<br/>The stricter of the policy and the request applies.

    alt Case 1: the proof meets the policy and the request
        API-->>UI: Redirect step with the code for the existing session
        Note over User,API: The session answers the request.<br/>No prompt, no attempt and no handoff.
    else Case 2: reauthentication, max_age=300
        API->>API: Create the flow and its attempt for the session
        API-->>UI: Steps for the methods in required_factors (password, totp)
        User->>UI: Password and TOTP code
        UI->>API: Submit the steps
    else Case 3: step-up, urn:zitadel:loa:1fa:phr
        API->>API: Create the flow and its attempt for the session
        API-->>UI: Steps for the methods in required_factors (password, totp)
        User->>UI: Password and TOTP code
        UI->>API: Submit the steps
        API->>Rel: Evaluate the factor_enrollment policy (auth.factor.enroll)
        Rel-->>API: allow
        API-->>UI: Step for the passkey enrollment
        User->>UI: Enroll a passkey
        UI->>API: Submit the step. The enrollment counts as a check.
    end

    opt Cases 2 and 3
        API->>Rel: Evaluate the authentication policy (auth.attempt.hand_off)
        Rel-->>API: No rule fails
        API->>API: Compare acr_values and max_age with the proof
        API-->>UI: Redirect step with the handoff and the code
        UI->>API: Exchange the handoff (POST /sessions/exchange)
        API->>Sess: Add the new checks to the same session
    end

    UI-->>App: Redirect with the code
    App->>API: Token request with the code
    API-->>App: Tokens with acr, amr and auth_time
    App->>App: Verify acr, and compare auth_time with its own max_age
```

The table shows the request and the result of each case.

| Case | Request of the app                   | Result                                                                                                                                                                                         |
| ---- | ------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1    | A value that the proof already meets | The user is not prompted.                                                                                                                                                                      |
| 2    | `max_age=300`                        | The checks are older than `max_age`, so the user enters the password and a new TOTP code.                                                                                                      |
| 3    | `acr_values=urn:zitadel:loa:1fa:phr` | The user has no passkey. The user enters the password and a TOTP code in the same attempt ([§4.3](#43-first-enrollment), rule 1) and enrolls a passkey, which `first_enrollment: none` allows. |

A token has an `acr` claim only when the app sent `acr_values`, so the token of
case 2 has none.

### A.5 Session API

The following diagram shows the calls of an app that uses the session API in
place of an authorization request. The app shows its own login and makes every
call with its project secret. The checks, the evaluations and the cases are the
same as in A.1, A.2 and A.4.

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant App as App<br/>(own login)
    participant API as Server
    participant Rel as Serving release<br/>(policies, user schema)
    participant Sess as Session<br/>(proof)

    User->>App: Start sign-in, or return with a session
    App->>API: Create the attempt (POST /auth_attempts)
    API->>API: Create the attempt, pinned to the serving release
    opt The attempt is for an existing session
        API->>Sess: Read the completed checks
        API->>Rel: Evaluate the authentication policy (auth.attempt.hand_off)
    end
    API-->>App: state and required_factors

    loop Until the state is completed
        User->>App: A method from required_factors
        App->>API: Create a challenge and verify it<br/>(POST /auth_attempts/{attempt_id}/challenges, then /verify)
        API->>Rel: Evaluate the authentication policy (auth.attempt.hand_off)
        API-->>App: state and required_factors
    end

    App->>API: Hand off the attempt (POST /auth_attempts/{attempt_id}/handoff)
    API-->>App: handoff_token
    App->>API: Exchange the handoff (POST /sessions/exchange)
    API->>Sess: Create the session, or add the new checks to the session of the attempt
    API-->>App: Session, session_token and auth_time
```

The session API differs from an authorization request in four points.

- **Existing session:** For a session reuse or a sensitive action, the app sends
  the `session_id` and the `session_token` of the session when it creates the
  attempt. The attempt starts with the checks of the session.
- **No new check:** An attempt that needs no new check is `completed` when it is
  created. The app still hands the attempt off and exchanges the handoff.
- **Result:** The app gets the session with `auth_time` and no tokens
  ([§4.2](#42-step-up-and-reauthentication-sensitive-actions)).
- **Refusal:** A refused request has the code
  `att.unmet_authentication_requirements`.
