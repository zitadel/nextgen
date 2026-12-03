# Security defaults for the policy work

Which security rules the server hard-codes today, which of them customers
should be able to set, and what has to be true before any of them becomes a
setting of an operation policy
([ADR 066](../../adrs/066-operation-policies.md)). Nothing here changes
behaviour; it prepares the policy work.

The rule this note applies, as the owner set it on 2026-12-02 and 2026-12-03:

- **A contested default** is a rule customers could see differently. It ships
  with a sensible default now, its ADR names it as a setting for the policy
  work, and no further hard-coded rule is stacked on it.
- **A floor** is a correctness or isolation property no customer would want
  lowered. It stays fixed in the domain, as ADR 066 keeps the 64-code-point
  password cap.

This is the second version. The first was reviewed on 2026-12-03 from five
sides: a fact-check against the code, a sweep for missed rules, a feasibility
check against the engine (the rule sketches were compiled), a survey of what
other products expose and what standards ask, and an adversarial review. The
recommendations below are that review's. **The decisions marked "open" are
the owner's and are not taken.**

State as of `main` at 633442e (2026-12-03):

- `claude/oauth-lasting-grants` is not on the remote, so nothing from it is
  counted.
- `claude/console-connected-apps` is open as #3623 and adds the Console page
  that lists and revokes consents.
- `claude/mcp-old-client-refusal` is open as #3622 and changes only what the
  refusal tells an old client.
- Personal access tokens are off by default (`personal_access_tokens.enabled`)
  and no deployment turns them on.
- OAuth is off by default (`oauth.enabled`); the hosted cloud turns it on, and
  sets `oauth.consent_skip` to false until #3623 lands.

Paths: `api/` stands for `apps/api/internal/`, `cmd/` for `apps/api/cmd/`.

## What to expose

| Rule | Recommendation | Why |
|---|---|---|
| Session absolute and idle timeout, per project | Expose | Every surveyed product has it. NIST SP 800-63B-4, ASVS 5.0 and PCI DSS 4.0.1 ask for both |
| Required second factor | Expose; not built | The first enterprise ask. Nothing is wired today |
| Failed-attempt lockout | Expose; not built | PCI needs 10 attempts and 30 minutes to be reachable. Needs hidden settings first |
| Password composition and blocklist | Expose | Settings on an existing operation. NIST forbids composition rules and PCI requires them, so both must be possible |
| Third-party client admission: scopes, loopback, host patterns | Expose, tighten-only | Today every scope may be asked. Belongs at the authorization request |
| Grant idle and absolute lifetime | Expose, capped at today's 14 days at first | Table stakes elsewhere. A bound can be widened later and never narrowed |
| Sign-in provider rules: allowed domains, account linking | Expose; not built | "Only @acme.com" and SSO migration. Has no ADR yet |
| Invitation lifetime, bound to an address | Expose, capped at today's 72 hours | Common elsewhere. The link is a bearer credential that can carry admin |
| Audit retention and export, per project | Expose | PCI wants 12 months; customers want their own sink |
| PAT lifetime, sign-in window, count | Server config, not a policy | PATs exist only on the platform project, so no customer can set them |
| Remembered consent: duration and renewal | Keep fixed | No surveyed product exposes it |
| What a password set ends | Keep fixed, and end sessions too | ADR 037 lists a reset as an event that ends sessions; today it does not |
| MCP confirmation window, access-token lifetime, PKCE, consent for loopback clients | Keep fixed | Floors |
| A grant that outlives its session | Fixed behaviour behind guards, not a customer switch yet | It is the norm elsewhere, but see [Lasting grants](#lasting-grants) |

## Before anything is configurable

Five properties of the engine and the ADR as built decide whether a setting is
safe to expose. Each is an open decision.

### 1. What a missing policy means (open)

ADR 066 has no server defaults: a setting left out switches its rule off, and
a release that pins no instance has no policy (`api/policy/engine.go:211-213`).
For a setting that may only tighten, that is fine: the constant stays in the
domain as the guard. For a setting a customer may loosen, it fails open:

- a deleted file, a release built without `policies`, or a rollback gives the
  loosest state, and removal writes no `policy.*` event;
- every release built before a template ships pins no instance for it, so a
  server upgrade would silently remove the limit for every deployed project;
- a config rule cannot require a setting, since it is skipped when a setting
  it reads is unset.

**Recommended:** today's value stays in Go as the guard and yields only to a
value the project sets. Two gates already work this way
(`api/service/user_create_policy.go:53-55`, `PasswordLengthBounds` in
`api/service/password_policy.go`), so it needs ADR wording and no engine
change. The alternative, a `default` key on the template, touches the template
parser, `Bind`, the compat record, the spec parity test and `constraints`, and
needs a new way to say "explicitly off".

Whatever is chosen, **a setting starts with today's value as its bound**. A
bound can be widened later and never narrowed
(`api/policy/compat_test.go`), so "consent up to a year" is a later change
with evidence, not a first version.

### 2. Which deployment's policy applies (open)

A request gets the policy of the release that serves it
(`api/service/policy.go:368`). A preview URL shares the project's users and
resolves its own release (ADR 085), so a preview without a password policy
sets real passwords unchecked. `auth.client.admit` already refuses to let the
deployment a code names choose the policy at the token endpoint.

**Recommended:** every security operation resolves from the primary
deployment, or a preview may only tighten.

Outside four handlers (flow create, flow steps, `setUserPassword`,
`createAuthAttempt`) no release is on the request at all, and the gate would
answer a 500 (`api/service/runtime.go:340-345`). Each new operation has to say
where its policy comes from:

| Operation | Resolves from |
|---|---|
| Token refresh | The newest primary deployment to the grant's issuer, as `auth.client.admit` does (`api/oauth/token.go`) |
| Consent | The flow's sealed release |
| Invitation create | The project's newest primary deployment. A project that never deployed could then invite nobody |
| PAT create | The platform project's primary deployment |
| An MCP confirmation | Nothing: it has no project and no storage |

### 3. Settings that must stay private (open)

Every active setting is disclosed: `constraints` returns it, a violation
carries it, and a decision event stores it. The engine has no private marker
(`api/policy/template.go:374` refuses any other key); today's gates hide
values by hand. ADR 066 and ADR 078 §4 already make the marker a prerequisite
for hidden rules.

Not to be public before sign-in: allow-lists (the existing `document_hosts`
included), lockout thresholds, grant lifetimes, and what a password reset
does or does not end.

### 4. Settings that do something rather than refuse (open)

A rule is a boolean the operation must satisfy, and a template refuses a
setting no rule reads (`api/policy/engine.go:140-146`). A lifetime the server
stamps, what a password set ends, and whether a creation notifies someone are
effects, not checks.

**Recommended:** amend ADR 066 with the "named outputs of other types next to
the rules" it already anticipates: a typed, bounded setting the operation's Go
code reads, with no rule, kept out of `constraints`. The change is small (a
marker, one skipped check, a typed accessor), but it **depends on decision
1**: an effect that is on today must stay on when its setting is left out.

### 5. What a change does to what already exists (open)

ADR 066 asks each policy to state its change impact. For every lifetime
below:

- a tightening applies to grants and consents made under the looser policy,
  because a refresh follows the current release;
- a loosening does nothing for what is already stamped, unless the stamp
  becomes the technical bound and the age is derived at use;
- a session freezes its values at sign-in (ADR 072 §4), so a tightening takes
  up to the old lifetime to arrive;
- a PAT's lifetime is checked at creation, so existing tokens keep theirs.

A deploy that loosens or removes a security setting should write an event of
its own.

## Inventory

**Home** names where the setting would live. Operation names follow ADR 066's
rule (the event's action in base form) and are proposals. Units belong in the
setting's name (`max_age_seconds`), since a rule name is public and never
renamed.

### Expose to customers

| # | Rule | Decided | Coded | Default today | Home and shape | Needs first |
|---|---|---|---|---|---|---|
| 1 | Session absolute lifetime | ADR 072 §1, §4 (Proposed) | `api/domain/session.go:21`, `:75-86`; `session.default_ttl`, `session.max_ttl` (`cmd/server/server.go:1022-1023`) | 24 h, server-wide; a sign-in may ask for up to 720 h | Project setting (ADR 072 §4) or an effect of `session.establish`; integer seconds, frozen at sign-in | Decision 4, or ADR 072's settings |
| 2 | Session idle timeout | ADR 072 §1-3 (Proposed) | not built | none | As row 1 | ADR 072 built |
| 3 | Which factors complete a sign-in; a required second factor | ADR 010; `docs/design/flowengine/session-api.md` (draft) | `api/domain/auth_attempt.go:207`; `api/service/auth_attempt.go:377-383` (TODO) | Any one of password, passkey or linked SSO. Required checks are always empty; TOTP has storage only | `auth.check`, or assurance profiles with `x-freshness` | One mechanism chosen: the same choice decides rows 21 and 25 |
| 4 | Failed-attempt limits and lockout | ADR 078 §4, ADR 088 (Draft) | `api/domain/auth_check.go:68-76` counts only | none | `auth.check`: integer counts bounded by the guard | A guard, decision 3, an outcome besides deny, audit mode (ADR 078 §4) |
| 5 | Password composition and blocklist | ADR 066 scope ("a blocklist, if projects ask") | `api/policy/templates/auth.factor.password.set.json` | Length and history only | Existing `auth.factor.password.set`: `composition` enum, `blocklist` boolean. History's bound of 4 is a bound to widen, not a floor | Nothing |
| 6 | Password expiry | none | none | never | `auth.check` (it is checked at sign-in, not at set) | Row 4's operation |
| 7 | Scopes a client nobody vouched for may ask | ADR 082 §9, ADR 092 §8 | not coded | every scope | New `auth.request.create` (`auth.request.created` exists): `unvouched_scopes` list, 64 entries of 64 bytes | Decision 3; "vouched" defined |
| 8 | Loopback clients on an issuer | ADR 082 §9 | `api/service/flow_auth_request.go:89`, `:185-201` | admitted, asked each time | `auth.request.create`: `admit_loopback` boolean | An exemption for first-party clients: the CLI's own client is public and loopback |
| 9 | Host patterns for client documents | ADR 082 §9, ADR 092 §8 | `api/service/client_admission_policy.go` | whole hosts only | Widen the existing `document_hosts` to accept `*.vendor.com` entries, read by its one rule | A guard against shared suffixes. A pattern admits and never vouches |
| 10 | Grant idle lifetime | ADR 037 | `api/domain/refresh_grant.go:20`; stamped in `api/service/refresh_grant.go:286-293` | 14 days unused, never past the session | New `auth.token.issue` (refresh): `max_idle_days`, 1 to 14 | Decision 2; the age derived at use |
| 11 | Grant absolute lifetime | not decided | not coded | the session bounds it | As row 10: `max_age_days`, counted from the person's last consent answer | Mandatory before a grant outlives its session |
| 12 | Who a sign-in provider admits, whether an account is created, linked and refreshed | Design note only: `docs/design/idp/1-resource-model.md` | `api/idp/connection.go:62-86`, `:117`; `api/service/flow_sso_identity_resolver.go:258-262` | Any account at the provider, created just in time, never linked to an existing account, never refreshed | Settings of the connection, beside `creation` and `verified_claims` | An ADR. Floor: never link on an unverified claim |
| 13 | Address verification before an account is created or signed in | none | not built; no sender exists | any address creates an account and a session | Flow definition or `user.create` | A sender |
| 14 | Invitation lifetime | ADR 086 (lists a configurable expiry as out of scope) | `api/domain/invitation.go:6` | 72 hours | New `invitation.create`: effect, `max_age_hours`, 1 to 72 | Decision 4 |
| 15 | An invitation is an unaddressed bearer link | ADR 086 §2, §10 | `api/service/invitation.go:20`, `Accept` | Whoever is signed in and holds the link gets the role, admin included; 100 pending | `invitation.create`: bind to an address or a domain; no admin by link | Nothing |
| 16 | Audit retention, export and which decisions are recorded | ADR 049 §2-3, ADR 093 §4 | `cmd/server/server.go:1058-1065` | 30 days for every project; export off and operator-owned; denials only | Per project. Floor: the longest guard window (ADR 078 §3) | A per-project sink |
| 17 | Passkey user verification, attestation, synced passkeys | ADR 013 (Proposed), ADR 056 | `api/flowengine/state_machine.go:330`; `api/domain/user_passkey.go:497-500` | `preferred`, `none`, any authenticator | New `auth.factor.passkey.enroll`: `user_verification` enum. At enrolment only: ADR 066 keeps sign-in free of rules a stored credential predates | Nothing |
| 18 | Sign-in and sign-up reveal whether an account exists | ADR 078 §3 ("an oracle this ADR does not close") | `api/flowengine/routing.go:223`; `api/flowengine/state_machine.go:65-67` | distinct outcomes | Flow engine; no home yet | A design |
| 19 | Sign-up through a sign-in provider skips the sign-up challenge | ADR 088 §5 | `api/service/signup_protection.go:19-23` | unchallenged; `user.create` is not evaluated | Existing `user.create` | Nothing |
| 20 | Signing algorithm and key rotation | ADR 082 §7; ADR 039 §1 (per-project maximum key age) | `api/service/access_token.go:103`; `api/service/keys.go:308-310` | EdDSA only; keys never rotate | Project setting, as ADR 039 names it | Rotation built |

Also contested, with no home in a project's configuration: every operator is a
standing admin of every customer project, with no expiry, and operator reads
are not recorded in the customer's events (ADR 075;
`api/bootstrap/platform/operators.go`). Account recovery by email is not built;
ADR 038 §4 already names it a per-project setting.

### Operator settings, not customer policy

PATs exist only for the platform project's people, and a project has one
instance per operation, so no customer could set these
([ADR 095 §9](../../adrs/095-personal-access-tokens.md) says the same). A
server config key read in Go delivers them without a policy operation. They
become a policy only if PATs reach customer projects.

| # | Rule | Decided | Coded | Default today | Shape |
|---|---|---|---|---|---|
| 21 | How recent a credential proof must be for a session to create a PAT | ADR 095 §5, §9 | `api/domain/personal_access_token.go:31`; `api/service/personal_access_token.go:184` (a person's OAuth token is exempt) | 15 min | at most 900 seconds |
| 22 | Longest PAT lifetime | ADR 095 §3 | `api/domain/personal_access_token.go:21` | 90 days | 1 to 90 days. ADR 095 rejected a year |
| 23 | Unexpired PATs a person holds | ADR 095 §3 | `api/domain/personal_access_token.go:25` | 50 | 1 to 50 |

### Fixed on purpose, though they look contested

| Rule | Coded | Today | Why fixed |
|---|---|---|---|
| How long a remembered consent lasts, and whether use renews it | `api/domain/consent.go:18` | 90 days from the last answer, not renewed | No surveyed product exposes either; consents elsewhere last until revoked. ADR 082's open point can close as "fixed", with tightening through `oauth.consent_skip` |
| What a password set for a person ends | `api/service/user.go:1166`, `:1560` | Their consents and those clients' grants; their PATs on the platform project. Not their sessions, and not a first-party client's grants | A reset is what a person does when they fear a takeover. ADR 037 lists it as ending sessions and refresh tokens, so "sessions survive" is a gap to close, not a default to expose. Only additions (ending other sessions on a self-service change) are settings |
| What deactivating a user ends | `api/service/project.go:631` (#553) | New sign-ins, refreshes and PATs stop; live sessions run to their expiry | A missing floor |
| A notice to the person when a PAT or a lasting grant is created | not built; no sender | none | ADR 095 names it the compensating control. NIST requires a notice when an authenticator is bound. Fixed on once a sender exists |
| How long an MCP call's "yes" counts | `api/mcp/handler.go:1006` | 5 min | Its state is keyed by the caller's own credential, so the window bounds only honest clients (ADR 092 open question 7). It has no project to resolve a policy from |
| Access-token lifetime | `api/domain/auth_request.go:23` | 5 min | Access tokens are not stored, so five minutes is the revocation window |
| Previous client secrets after a rotation | `api/domain/application.go:174` | 24 h, or revoked at once | The caller already chooses |
| Project secrets do not expire and cannot be rotated | `api/domain/project.go:129-143` | permanent | Later, with ADR 036's planes |

### Floors

| Rule | Where | Why it is a floor |
|---|---|---|
| A client nobody vouched for has tokens that end with the session | ADR 082 §9; `api/domain/refresh_grant.go:60-62` | It is the reason the platform issuer needs no login-only host. It is weaker than it reads: a PAT created through such a token outlives the session |
| Consent on every request for loopback, private-use scheme and `http` clients; credential-returning scopes are never remembered | ADR 082 amendment; `api/service/flow_auth_request.go:116`, `:165-173`, `:201` | RFC 8252 §8.6: the client's identity cannot be assured |
| What counts as "on the device" | `api/service/flow_auth_request.go:185` | A browser's reading of a host is not a preference |
| PKCE S256 for public clients, required `state`, exact redirect match, https or loopback `http` | `api/oauth/authorize.go:343-368`; `api/domain/application.go:587-601` | Protocol correctness |
| Authorization code: 1 min, single use; refresh reuse grace 1 min | `api/domain/auth_request.go:21`; `api/domain/refresh_grant.go:26` | Replay windows |
| Client document fetch: public addresses, no redirects, size and time limits | ADR 061; `api/service/client_document.go:25-37` | SSRF. Narrowing the hosts a project may fetch from is compatible (ADR 061 §10) |
| A client that cannot ask its user is refused a destructive MCP call | ADR 092 §6; `api/mcp/handler.go:920-931` | Without the question there is no second guard. Not absolute: an `x-zitadel-asks` operation is sent, with its scope as the gate |
| Auth attempt 15 min, anonymous session 10 min, flow cookie 10 min, passkey challenge 5 min, proof of work 5 min | `api/domain/auth_attempt.go:117`, `:122`; `api/domain/session.go:16`; `api/api/flow_cookie.go:14`; `api/crypto/pow/protocol.go:16` | Ceremony windows |
| Password cap of 64, hash limits | `api/domain/user_password.go:18`; `password_hasher.limits` | Technical bounds |
| Sign-up proof of work and per-flow limits | `api/service/signup_protection.go:30-31` | ADR 078 §4: a policy tightens the guard and never replaces it |

## Lasting grants

The owner chose lasting grants, revocable by the person. Elsewhere a grant
outliving the session is the default and a switch for it is rare, so it fits
as fixed behaviour. It is not safe as built, for three reasons:

- A live session already answers a sign-in for an assured client with no page
  (`api/service/flow.go:300`). ADR 095 §9 and ADR 092 §8 still say none does.
  Exposure is small while a grant ends with its session and the hosted cloud
  keeps the consent step.
- A person who once ticks `personal_access_token.create` for a client lets it
  create PATs at any time, since a person's token is exempt from the sign-in
  window. Those PATs outlive the grant and a revoked consent.
- "Vouched" has two meanings in the ADRs (named by the admission policy; "none
  can be named yet") and none in code. The agents that want a lasting grant
  are public loopback clients, which RFC 8252 says cannot be assured.

Guards to build before a grant may outlive its session:

1. A recent credential proof when a lasting grant is issued. It belongs on
   the issue, as a guard in Go: a gate on the consent step is never evaluated
   when the consent is remembered.
2. Revoking a consent ends the PATs that client created (the record already
   holds `client_id`).
3. A refresh after the session ended drops scopes that return a credential.
4. A mandatory absolute lifetime (row 11).
5. "Vouched" defined, by exact client ID rather than by host.
6. The Console page that lists and revokes consents (#3623).

## What the engine holds, for whoever designs a setting

- A setting is an integer (bounds optional, so `0` is allowed only if the
  template says so), a boolean, an enum string, or a list of at most 64
  strings of 64 bytes. Context values are integers, booleans, strings and
  lists of them: an age is an integer computed in Go.
- "Set" means the key is present. A boolean set to `false` is set and its rule
  runs.
- A rule reads exactly the setting it is named after, and every active rule
  must hold. Two settings that are alternatives (a host list and a suffix
  list) therefore admit nothing together; they have to be one setting.
- An active rule whose context field is missing fails the evaluation with a
  500. A setting can only sit on a gate where every call site has the value.
- A minimum or maximum is a technical bound, not a product floor
  (ADR 066).
- A "deny" that means "show the consent step" is ADR 066's deferred `require`
  outcome, and would be recorded as a denial today.
- A new config rule on an existing template is refused by the compat test.
  The ADR needs a sentence allowing one that reads only settings added in the
  same change.

## What adding a setting costs

| Change | Pull request | Files | Lines |
|---|---|---|---|
| Engine: a setting may hold a list | #3496 | 10 | +373 / −21 |
| New operation `auth.client.admit`, one setting, plus its server config | #3499 | 82 | +6228 / −169 |
| New operation `user.create`, one setting, plus the setup wizard | #2839 | 87 | +5580 / −222 |

- **A new operation** is about 80 to 90 files. About a quarter is OpenAPI
  source, a tenth is generated code and a quarter is tests; 14 to 16 files are
  hand-written Go.
- **A new setting on an existing operation** has never been done in a pull
  request of its own. One existing setting is named in 45 to 48 files today,
  so expect 25 to 35 files, generated ones included.
- **Generating the spec from the templates** would save about a sixth of an
  operation's files and a tenth of its hand-written lines. The evaluate and
  test schemas describe the operation's input, which a template does not hold.
- The rows above need up to eight new operations (`auth.check`,
  `auth.request.create`, `auth.token.issue`, `session.establish`,
  `invitation.create`, `auth.factor.passkey.enroll`, and the two consent
  operations if they are not fixed), beside the three that exist. Grouping
  settings by the operation that makes the decision is what keeps that number
  from being one per rule.

## Recommended order

1. **Take decisions 1 and 2**, and write them into ADR 066. Every later step
   depends on them.
2. **Close the gaps that are not settings:** a password set ends sessions
   (ADR 037); deactivation ends sessions (#553); ADR 095 §9 and ADR 092 §8
   say what `main` does.
3. **Password composition and blocklist** (row 5): the one case that extends
   an existing operation and needs nothing first.
4. **Session lifetime and idle timeout per project** (rows 1 and 2), with ADR
   072.
5. **Client admission at the authorization request** (rows 7 to 9), after
   decision 3.
6. **Grant lifetimes, tighten-only** (rows 10 and 11).
7. **A required second factor and lockout** (rows 3, 4 and 6): the largest
   piece, and it settles which mechanism owns "how recent a proof is".
8. **Sign-in provider rules** (row 12), after an ADR.
9. **Invitations and audit retention** (rows 14 to 16).
10. **Lasting grants**, once their six guards exist.

The PAT settings (rows 21 to 23) are server config and can land at any point.

Until each step lands, the rule holds: the default stays as coded, the ADR
names it as a setting for this work, and nothing further is hard-coded on top.

## Open findings outside this note

- **Not confirmed by a test:** a customer-authored flow that offers passkey
  registration after an identifier-only step may enrol a passkey on an
  existing account without a credential.
  `PreparePasskeyRegistrationChallenge` (`api/domain/auth_attempt.go`)
  requires only a user factor, and the flow validator checks only that passkey
  is enabled. The default flow does not offer the step.
- The survey of other products was read from vendor documentation on
  2026-12-03, and a few entries from memory. Check a figure against its source
  before an ADR quotes it.
