# Policy catalog

Every operation a policy can guard. The template files under
[`internal/policy/templates/`](../../../apps/api/internal/policy/templates/) are what
the server runs; this index is what a reviewer reads. The two must agree, and
adding an operation adds a row here ([ADR 066](../../adrs/066-operation-policies.md#policy-catalog)).

## `auth.factor.password.set`

Evaluated before a password is stored, whichever path stores it.

| | |
|---|---|
| Template | [`auth.factor.password.set.json`](../../../apps/api/internal/policy/templates/auth.factor.password.set.json) |
| Settings | `min_length` (1 to 64), `max_length` (1 to 64), `history_depth` (1 to 4); all optional, omitted means off |
| Config rules | `min_length_not_above_max_length` |
| Rules | `min_length`, `max_length`, `history_depth`, each named after the setting it reads |
| Context | `candidate.length`: code points of the NFC-normalized candidate; `self_service`: the user sets their own password; `history_matches`: one entry per kept password, current first; the rule reads only the first `history_depth` |
| Context builder and gate | `service.PasswordPolicy.CheckPassword` |
| Instance resolution | `service.PolicyService.ResolvePolicy` (a `service.PolicyResolver`): the revision the request's release pins, none when it pins none, none when the project published none |
| Denial | `user.password_policy_violation` (400) with `{ "violations": {...} }` in `details.details`; a password over the cap is reported as `max_length` with the effective maximum. In a flow (registration, SSO sign-up), field errors on the step that creates the user; a length violation is refused earlier, on the step that collects the password |
| Flow step bounds | `service.PasswordPolicy.PasswordLengthBounds` (a `flowengine.PasswordPolicy`): `min_length` and `max_length` on the password field of a step where the user chooses one, the cap when unset |
| Bounds tied to | `domain.MaxPasswordLength` (length bounds equal it); `domain.UserPasswordHistoryDepth` (history bound at most it plus the current password) |
| Domain guards, not policy | non-empty (`user.password_empty`, checked by the gate before the policy) and at most 64 code points (reported by the gate as `max_length`; `domain.HashPassword` keeps the check as the backstop) |
| Call site | `service.SetPasswordUserAction.Prepare`, before the hash: admin API, registration, SSO sign-up. Not gated: the bootstrap user import, which stores given hashes |
| History applies | only when the user sets their own password (`SetPasswordInput.SelfService`, read by the rule as `self_service`); no self-service path exists yet. The constraints projection still lists `history_depth`, since it needs no context |

## `user.create`

Evaluated before a sign-up creates a user, on the public plane
([ADR 088](../../adrs/088-abuse-protection-per-operation.md)). The guard, the
signup proof of work and its per-flow limits, applies with or without a
policy; the policy chooses the challenge and never switches the guard off.

| | |
|---|---|
| Template | [`user.create.json`](../../../apps/api/internal/policy/templates/user.create.json) |
| Settings | `challenge` (one of `zitadel_pow`); optional, omitted means the guard's own challenge |
| Config rules | none |
| Rules | `challenge`, named after the setting it reads |
| Context | `solved_challenge`: the challenge the request's proof solved, after the guard verified it |
| Context builder and gate | `service.UserCreatePolicy.Challenge` (which challenge a sign-up step issues) and `service.UserCreatePolicy.CheckSolved` (whether the solved one is it), called by `service.SignupProtection` |
| Instance resolution | `service.PolicyService.ResolvePolicy`, as for `auth.factor.password.set` |
| Denial | `flow.proof_invalid` (403), as for a missing or spent proof: the client refreshes the step and gets the challenge the policy names. No violations, as the live error carries none |
| Default policy | [`default-user-create-policy.json`](../../../packages/config/defaults/default-user-create-policy.json): the guard's challenge, written by `zitadel setup` and deployed by the platform project; `TestDefaultUserCreatePolicy_EqualsTheGuard` keeps it equal to `domain.SignupGateProvider` |
| Values tied to | `domain.SignupGateProvider` (the enum offers it; `TestUserCreateTemplate_OffersTheGuardsChallenge`) |
| Domain guards, not policy | the proof of work on every password or passkey sign-up from a flow, and the per-flow issuance and verification limits (`service.SignupProtection`) |
| Call site | `SignupProtection.Challenge` when a sign-up step renders: one whose `on_success` is `create_user`, or one carrying a passkey registration whose pending challenge was issued provisional, read from the sealed cookie. `SignupProtection.Consume` when the first submits, and in `FlowAuthAttempts.VerifyChallenge` before the second's attestation creates the user. Not gated: user creation through the API, whose credentialed callers are never challenged (ADR 088 §3), and sign-up through a sign-in provider, which needs an account at the provider |

## `auth.client.admit`

Evaluated before the OAuth server serves a client nobody registered: one
that presents the URL of its client ID metadata document as its client ID
([ADR 082 §9](../../adrs/082-oauth-and-oidc-server.md#9-registration)). It
narrows admission where an issuer admits such clients at all, which today is
the platform project's issuer only, and never switches off what holds for
every such client: consent on each request, public addresses only for the
fetch, tokens that end with the session.

| | |
|---|---|
| Template | [`auth.client.admit.json`](../../../apps/api/internal/policy/templates/auth.client.admit.json) |
| Settings | `document_hosts` (a list of at most 64 hosts of at most 64 bytes each); optional, omitted means a document from any host. An empty list admits none |
| Config rules | `document_hosts_are_hosts`: each entry is a host in lower case, with `:port` when its client IDs name one. An entry spelled any other way would match no client |
| Rules | `document_hosts`, named after the setting it reads |
| Context | `document_host`: the host of the client ID, and its port when the URL names one, as `domain.ParseClientDocumentID` admits it (lower case). The document is not read |
| Context builder and gate | `service.ClientAdmissionPolicy.Check`. A host longer than an entry may be is refused without asking the rule, whose cost estimate assumes no longer string |
| Instance resolution | `service.PolicyService.ResolveDeploymentPolicy` (a `service.DeploymentPolicyResolver`): the revision pinned by the release of the deployment the OAuth endpoint resolved, none when it pins none. A revoked release serves none, and no client |
| Denial | `clientdoc.not_admitted`. At the authorization endpoint `400` with `invalid_client` and a description that says the server does not admit clients whose document that host serves; at the token endpoint `401` with `invalid_client`. No violations: the answer never says which hosts the policy names. A sign-in keeps the policy it began under: a flow continues only a request of its own deployment (ADR 081 §10), so a deploy ends the sign-ins under way whatever its policy says |
| Platform project's policy | Built from the server's `oauth.client_document_hosts` and deployed with the platform's release at start (`platform.EnsureDeployed`). No host named deploys no policy |
| Values tied to | The entry pattern in the spec (`client-admit-config.yaml`) and in the config rule (`TestPolicySpec_ClientAdmitHostsMatchTheTemplate`) |
| Domain guards, not policy | Whether the issuer admits client documents at all (`service.PlatformClientDocuments`, the server's `oauth.client_documents`); a document on the server's own origin; everything read from the document (`domain.ParseClientDocument`) |
| Call site | `service.ClientDirectory`, before the document is fetched (`document`, and `Client` for a caller that names no deployment), so a host the policy does not name is never contacted. Every lookup of such a client goes through it: the authorization endpoint, the token endpoint for a code (with the project's newest primary deployment: the deployment a code names is its sender's word until the code is redeemed, and must not choose the policy) and for each refresh (with the newest deployment to the token's issuer, so a client the policy stops naming is refused at its next refresh; the grant is not deleted, and is answered again if the host returns to the list before the session ends), and the consent step. Not gated: clients of the project's applications |

## `auth.attempt.hand_off`

The factors a sign-in must prove before Zitadel hands the user to the
application (the authentication requirements ADR, #3369, §2). A project can
publish the policy and pin it in a release. Nothing evaluates it yet: sign-in
reads it with #3478.

| | |
|---|---|
| Template | [`auth.attempt.hand_off.json`](../../../apps/api/internal/policy/templates/auth.attempt.hand_off.json) |
| Settings | `mfa` (boolean): the proof must hold two different factor types. Optional, omitted means off. Only a passkey meets it so far |
| Config rules | none |
| Rules | `mfa`, a placeholder that holds for every value, so the template has a rule named after its setting. The enforcement replaces it |
| Context | none yet |
| Context builder and check | none yet (#3478) |
| Denial | none yet |
| Call site | none yet. No dry run (`POST /policies/evaluate` refuses the operation with `req.invalid`) and no `zitadel policy test` cases |
| Release checks | With `mfa: true`, `domain.ValidateRelease` refuses the release with `rel.invalid` when the `auth.factor.enroll` policy is missing or does not set `first_enrollment`, and when a user schema enables `password` or `sso` but not `passkey`. A schema that enables none of the three is not checked. For each flow definition of a checked schema, the `login` purpose must reach a step with a `passkey` action and the `register` purpose a step with a `passkey_register` action. The walk follows no transition with a `purpose`, no `user_not_found` or `sso_user_not_found` under `login`, and no `user_already_exists` or `user_not_found` under `register`. Only `login` and `register` are checked, and only when the flow has them. The default login flow is refused; the `passkey-first` preset passes |

## `auth.factor.enroll`

How a user enrolls a factor that a sign-in requires (the authentication
requirements ADR, #3369, §4.3). A project can publish the policy and pin it in
a release. Nothing evaluates it yet: enrollment reads it with #3523, and the
enrollment link with #3485.

| | |
|---|---|
| Template | [`auth.factor.enroll.json`](../../../apps/api/internal/policy/templates/auth.factor.enroll.json) |
| Settings | `first_enrollment` (one of `none`): a user without a passkey enrolls one after an existing method; `factor_enrollment_link_seconds` (1 to 2147483647): how long a passkey enrollment link an administrator issues stays valid. Both optional, omitted means off |
| Config rules | none |
| Rules | `first_enrollment` and `factor_enrollment_link_seconds`, placeholders that hold for every value the settings accept, so the template has a rule named after each setting. The enforcement replaces them |
| Context | none yet |
| Context builder and check | none yet (#3523, #3485) |
| Denial | none yet |
| Call site | none yet. No dry run (`POST /policies/evaluate` refuses the operation with `req.invalid`) and no `zitadel policy test` cases |
