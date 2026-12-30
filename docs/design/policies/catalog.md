# Policy catalog

Every policy, by name. The template files under
[`internal/policy/templates/`](../../../apps/api/internal/policy/templates/) are what
the server runs; this index is what a reviewer reads. The two must agree, and
adding a policy adds a section here ([ADR 066](../../adrs/066-operation-policies.md#policy-catalog)).

## `password`

Evaluated by `auth.factor.password.set`.

Evaluated before a password is stored, whichever path stores it.

| | |
|---|---|
| Template | [`password.json`](../../../apps/api/internal/policy/templates/password.json) |
| Settings | `min_length` (1 to 64), `max_length` (1 to 64), `history_depth` (1 to 4); all optional, omitted means off |
| Config rules | `min_length_not_above_max_length` |
| Rules | `min_length`, `max_length`, `history_depth`, each named after the setting it reads |
| Context | `candidate.length`: code points of the NFC-normalized candidate; `self_service`: the user sets their own password; `history_matches`: one entry per kept password, current first; the rule reads only the first `history_depth` |
| Context builder and gate | `service.PasswordPolicy.CheckPassword` |
| Instance resolution | `service.PolicyService.ResolvePolicy` (a `service.PolicyResolver`): the revision the request's release pins, none when it pins none, none when the project published none |
| Denial | `user.password_policy_violation` (400) with `{ "policy": "password", "operation": "auth.factor.password.set", "violations": {...} }` in `details.details`; a password over the cap is reported as `max_length` with the effective maximum. `createSignUp` answers the same error |
| Bounds a sign-up shows | `service.PasswordPolicy.PasswordLengthBounds`: `password_length` on the `password` action of `createSignUp`, the cap when unset |
| Bounds tied to | `domain.MaxPasswordLength` (length bounds equal it); `domain.UserPasswordHistoryDepth` (history bound at most it plus the current password) |
| Domain guards, not policy | non-empty (`user.password_empty`, checked by the gate before the policy) and at most 64 code points (reported by the gate as `max_length`; `domain.HashPassword` keeps the check as the backstop) |
| Call site | `service.SetPasswordUserAction.Prepare`, before the hash: admin API and sign-up. Not gated: the bootstrap user import, which stores given hashes |
| History applies | only when the user sets their own password (`SetPasswordInput.SelfService`, read by the rule as `self_service`); no self-service path exists yet. The constraints projection still lists `history_depth`, since it needs no context |

## `sign_up`

Evaluated by `user.create`.

Evaluated before a sign-up creates a user, on the public plane
([ADR 088](../../adrs/088-abuse-protection-per-operation.md)). The guard, a
solved challenge, applies with or without a policy; the policy chooses the
challenge and never switches the guard off. It also says whether strangers may
sign up at all.

| | |
|---|---|
| Template | [`sign_up.json`](../../../apps/api/internal/policy/templates/sign_up.json) |
| Settings | `open` (boolean): whether strangers may sign up; optional, omitted means they may. `challenge` (`zitadel_pow` or `turnstile`); optional, omitted means `zitadel_pow` |
| Config rules | none |
| Rules | `open` and `challenge`, each named after the setting it reads |
| Context | `solved_challenge`: the challenge the request's proof solved, after the guard verified it |
| Context builder and gate | `service.UserCreatePolicy.OpenChallenge` (whether a sign-up is open, and the challenge it has to solve) and `service.UserCreatePolicy.CheckSolved` (whether the solved one is it) |
| Instance resolution | `service.PolicyService.ResolvePolicy`, as for `password` |
| Denial | `sign_up.closed` (403) when `open` is `false`. `sign_up.captcha_refused` (403) for a missing, wrong or spent proof: the client asks for a new challenge. No violations, as the live errors carry none |
| Default policy | [`default-user-create-policy.json`](../../../packages/config/defaults/default-user-create-policy.json): the guard's challenge, written by `zitadel setup` and deployed by the platform project; `TestDefaultUserCreatePolicy_EqualsTheGuard` keeps it equal to `domain.SignupGateProvider` |
| Values tied to | `domain.SignupGateProvider` (the enum offers it; `TestUserCreateTemplate_OffersTheGuardsChallenge`) |
| Domain guards, not policy | a solved challenge on every password or passkey sign-up, and the limits on how often one attempt gets and checks a proof of work (`service.SignupProtection`) |
| Call site | `createSignUp`: `OpenChallenge` before anything else, and the solved challenge before the answer says that a value is taken and before an account is created. A sign-up that sets up a passkey solves it once, before the account waits on the attempt. A stranger who comes back from a provider is refused when `open` is `false`, and solves no challenge, since that sign-up needs an account at the provider. Not gated: user creation through the API, whose credentialed callers are never challenged (ADR 088 §3) |

## `client_admission`

Evaluated by `auth.client.admit`.

Evaluated before the OAuth server serves a client nobody registered: one
that presents the URL of its client ID metadata document as its client ID
([ADR 082 §9](../../adrs/082-oauth-and-oidc-server.md#9-registration)). It
narrows admission where an issuer admits such clients at all, which today is
the platform project's issuer only, and never switches off what holds for
every such client: consent on each request, public addresses only for the
fetch, tokens that end with the session.

| | |
|---|---|
| Template | [`client_admission.json`](../../../apps/api/internal/policy/templates/client_admission.json) |
| Settings | `document_hosts` (a list of at most 64 hosts of at most 64 bytes each); optional, omitted means a document from any host. An empty list admits none |
| Config rules | `document_hosts_are_hosts`: each entry is a host in lower case, with `:port` when its client IDs name one. An entry spelled any other way would match no client |
| Rules | `document_hosts`, named after the setting it reads |
| Context | `document_host`: the host of the client ID, and its port when the URL names one, as `domain.ParseClientDocumentID` admits it (lower case). The document is not read |
| Context builder and gate | `service.ClientAdmissionPolicy.Check`. A host longer than an entry may be is refused without asking the rule, whose cost estimate assumes no longer string |
| Instance resolution | `service.PolicyService.ResolveDeploymentPolicy` (a `service.DeploymentPolicyResolver`): the revision pinned by the release of the deployment the OAuth endpoint resolved, none when it pins none. A revoked release serves none, and no client |
| Denial | `clientdoc.not_admitted`. At the authorization endpoint `400` with `invalid_client` and a description that says the server does not admit clients whose document that host serves; at the token endpoint `401` with `invalid_client`. No violations: the answer never says which hosts the policy names. A sign-in keeps the policy it began under: a flow continues only a request of its own deployment (ADR 081 §10), so a deploy ends the sign-ins under way whatever its policy says |
| Platform project's policy | The server's `oauth.client_document_hosts`, read at the check (`service.ClientAdmissionPolicy.WithPlatformHosts`). No host named admits a document from any. What the project's release pins is not asked |
| Values tied to | The entry pattern in the spec (`client-admit-config.yaml`) and in the config rule (`TestPolicySpec_ClientAdmitHostsMatchTheTemplate`) |
| Domain guards, not policy | Whether the issuer admits client documents at all (`service.PlatformClientDocuments`, the server's `oauth.client_documents`); a document on the server's own origin; everything read from the document (`domain.ParseClientDocument`) |
| Call site | `service.ClientDirectory`, before the document is fetched (`document`, and `Client` for a caller that names no deployment), so a host the policy does not name is never contacted. Every lookup of such a client goes through it: the authorization endpoint, the token endpoint for a code (with the project's newest primary deployment: the deployment a code names is its sender's word until the code is redeemed, and must not choose the policy) and for each refresh (with the newest deployment to the token's issuer, so a client the policy stops naming is refused at its next refresh; the grant is not deleted, and is answered again if the host returns to the list before the session ends), and the consent step. Not gated: clients of the project's applications |

## `authentication`

Listed for `auth.attempt.hand_off`, `token.refresh` and `session.read`.

What every session in the project has to prove
([ADR 097 §2](../../adrs/097-authentication-requirements.md#2-policy-configuration)).
A project can publish the policy, and a release pins it.

| | |
|---|---|
| Template | [`authentication.json`](../../../apps/api/internal/policy/templates/authentication.json) |
| Settings | `mfa_enforced` (boolean): the proof must hold at least two different factor types; optional, omitted means off |
| Config rules | none |
| Rules | `mfa`, which reads `mfa_enforced`: holds when the setting is `false` or omitted, or when `proof.factor_types` is at least 2. The engine evaluates the rule for every listed operation |
| Context | `proof.factor_types`: the number of different factor types the verified checks prove (`domain.FactorTypes`). The types are knowledge and possession, so the number is never above 2. A password is knowledge, a passkey possession, and user verification on a passkey knowledge. A passkey enrolled in the attempt counts as a passkey. The identifier and an external sign-in count as none |
| Context builder and gate | `service.AuthenticationPolicy.Check`, built for one operation with `service.NewAuthenticationPolicy`. It records the denial only for a caller that refuses its operation |
| Denial | `att.unmet_authentication_requirements` (409) from the handoff. The error has no `violations`, as the policy has one rule. The denial is recorded as a `policy.evaluate.denied` event with the violation `mfa`, when the server records denied decisions. A sign-in gets no error: its answer stays `in_progress` and lists the actions of a second factor. The same holds for a session that does not answer an authorization request, and that denial is recorded too |
| Call site | `AuthAttemptService.CheckRequirements` for `auth.attempt.hand_off`, with the policy of the release the attempt was created under. `Handoff` refuses on a denial, also for a step-up attempt. Creating, reading or verifying an attempt whose checks are otherwise complete evaluates too and reports `in_progress` on a denial, with no event. For the attempt API and the sign-in calls, `AuthAttemptService.ListCompletingMethods` then evaluates each method the user has enrolled added to the checks, an enrolled passkey as one with user verification, and `required_factors` lists those allowed. After a passkey without user verification, the next passkey challenge asks for it as `required`. An attempt without a release, an internal attempt, and an expired or handed-off attempt are not evaluated. `sessionMayAnswer`, when a sign-in starts for an authorization request, for `auth.attempt.hand_off` too, with the policy of the release that serves the request and the factors of the browser's session: on a denial the session does not answer the authorization request. It is the last check of the session, so a session that fails an earlier check is not recorded. Consent is checked after it. `token.refresh` and `session.read` have no live call site. `service.PolicyService.Evaluate`: `POST /policies/evaluate` builds the gate for the request's `operation` and states the checks in `facts.completed_factors`. A refusal has `violations`, and the `code` only for `auth.attempt.hand_off` when the facts hold a password, a passkey or an external sign-in. `zitadel policy test` sends the cases of `authentication.test.json` there |
| Release checks | With `mfa_enforced: true`, `domain.ValidateRelease` refuses the release with `rel.invalid` when the `factor_enrollment` policy is missing or does not set `first_enrollment`, and when a user schema enables `password` or `sso` but not `passkey`. The default user schema enables both |

## `factor_enrollment`

Listed for `auth.factor.enroll`. No operation evaluates it yet.

How a user enrolls an authentication method
([ADR 097 §4.3](../../adrs/097-authentication-requirements.md#43-first-enrollment)).
A project can publish the policy, and a release pins it.

| | |
|---|---|
| Template | [`factor_enrollment.json`](../../../apps/api/internal/policy/templates/factor_enrollment.json) |
| Settings | `first_enrollment` (one of `none`): a user needs no administrator to enroll the first method of a factor type; `factor_enrollment_link_seconds` (1 to 2147483647): how many seconds an enrollment link is valid after an administrator issues it. Both optional, omitted means off |
| Config rules | none |
| Rules | `first_enrollment` and `factor_enrollment_link_seconds`, each named after the setting it reads. Placeholders that hold for every value the settings accept |
| Context | none |
| Context builder and gate | none; enrollment evaluates the policy with #3523, and #3485 issues the enrollment link |
| Denial | none |
| Call site | none. `POST /policies/evaluate` has no branch for the policy and refuses it with `req.invalid`, and `zitadel policy test` takes no test file for it |
