# Security defaults for the policy work

An inventory of the security rules the server hard-codes today that customers
could reasonably want set differently, and how each would become a setting of
an operation policy ([ADR 066](../../adrs/066-operation-policies.md)). Nothing
here changes behaviour; it prepares the policy work.

The rule this note applies, as the owner set it on 2026-12-02 and 2026-12-03:

- **A contested default** is a rule customers could see differently. It ships
  with a sensible default now, its ADR names it as a setting for the policy
  work, and no further hard-coded rule is stacked on it.
- **A floor** is a correctness or isolation property no customer would want
  lowered. It stays fixed in the domain, as ADR 066 keeps the 64-code-point
  password cap.

State as of `main` at 633442e (2026-12-03). The branches
`claude/oauth-lasting-grants` and `claude/console-connected-apps` are not on
the remote, so nothing from them is counted. `claude/mcp-old-client-refusal`
is pushed, has no pull request yet, and is noted where it matters.

## Two things the engine cannot hold yet

Most rules below fit the template format as it is: a gate that compares a
derived value with an integer, boolean, enum or list setting, and denies.
Two kinds do not, and they decide the order.

### 1. A default that is not "off"

ADR 066 has no server defaults: a setting left out switches its rule off, and
a project without an instance has no policy. ADR 078 §4 adds that a policy
tightens a guard and never replaces it. Today's contested defaults are a
problem for that model in two different ways:

- **A default the policy may only tighten** (a PAT's 90-day cap, the 15-minute
  sign-in window). The constant stays in the domain as the guard. The template
  bounds its setting by it, as `max_length` is bounded by
  `domain.MaxPasswordLength`. Fits today.
- **A default a customer may want looser** (a remembered consent longer than
  90 days, a grant that outlives its session, sessions longer than a day). If
  the domain constant stays as a guard, no policy can loosen it. If the
  constant becomes the template's technical bound instead, a project without
  an instance gets that bound, which is looser than today.

Two patterns already exist to carry a default that is not "off":

- **The platform project's policy is built from server config** at start
  (`oauth.client_document_hosts` becomes its `auth.client.admit` instance,
  `platform.EnsureDeployed`). This fits every rule that only the platform
  project has today: PATs, the MCP endpoint, the platform issuer's admission.
- **`zitadel setup` writes a recommended instance** into the project's
  `.zitadel/policies/`, as it writes `min_length: 15` and
  `default-user-create-policy.json`. That makes the default visible in the
  project, but a project that never ran setup, or deleted the file, has none.

**Decision needed (owner):** for a customer-facing rule that may be loosened,
does a project without an instance get today's value (an ADR 066 amendment:
"a template may name the value an omitted setting stands for") or the
technical bound (setup writes today's value, and a missing file means the
bound)? The first is safer and smaller. The second keeps ADR 066 as written.
Until this is decided, ship such rules only on the platform project, through
server config.

### 2. A setting that does something rather than refuses

A rule is a boolean the operation must satisfy. Some contested defaults are
effects instead: what a password set ends, whether a creation notifies
someone, how long a session is made to last. A template refuses a setting
that no rule reads, so these cannot be expressed today. There are two ways
to model them:

- **Turn the effect into a gate at the point of use.** "A password set ends
  sessions" becomes a rule on session use that denies a session signed in
  before the password's `set_at`. PATs already work this way for creation
  (`internal/domain/personal_access_token.go:128-132`). This works without
  an amendment, but it costs an evaluation on every use and splits one
  decision across several operations.
- **Amend ADR 066 so a template may declare an effect setting:** a typed,
  bounded value that the operation's Go code reads from the bound instance,
  validated, versioned and shown in `constraints` like any setting, with no
  rule. This is recommended for "what a password set ends", notifications and
  session lifetimes. It is one amendment plus a small engine change, and it
  keeps each decision on the operation that makes it.

Session lifetimes already have a destination of their own: ADR 072 §4
recommends project settings (PR #1347), frozen into the session at sign-in.
Whether that becomes an effect setting of a policy or stays a project
setting is the same question.

## Inventory

**Kind** is *gate* (fits today), *gate, looser* (fits once decision 1 is
made), or *effect* (needs decision 2). Shapes use what the engine holds:
`int` with bounds, `bool`, `enum`, and `list` (array of strings, PR 3496).
Durations are integers in seconds or days, bounded by the technical cap.
Operation names follow ADR 066's naming rule and are proposals where they
are new.

### Contested defaults

| # | Rule | Decided | Coded | Default today | Why contested | Policy (operation) | Setting | Kind |
|---|---|---|---|---|---|---|---|---|
| 1 | How recent a credential proof must be for a session to create a PAT | ADR 095 §5, §9 | `apps/api/internal/domain/personal_access_token.go:31` (`PersonalAccessTokenSignInWindow`) | 15 min | Banks want 5, internal tools want 60. The comment already calls it "one constant until it becomes a policy setting" | new `personal_access_token.create` | `max_sign_in_age` int, seconds, 60..15 min (domain value is the bound) | gate |
| 2 | Longest PAT lifetime | ADR 095 §3, §9 | `personal_access_token.go:21` (`PersonalAccessTokenMaxLifetime`) | 90 days | Compliance regimes want 30; CI owners want a year. ADR 095 says "raising it then breaks nobody" | `personal_access_token.create` | `max_lifetime` int, days, 1..90 now (raise the bound if decision 1 allows) | gate (looser if raised) |
| 3 | How many unexpired PATs a person holds | ADR 095 §3 | `personal_access_token.go:25` (`PersonalAccessTokenMaxLive`) | 50 | A ceiling only; some want fewer | `personal_access_token.create` | `max_live` int, 1..50 | gate |
| 4 | A recent credential proof when a person approves a lasting OAuth grant | ADR 082 §9 (issuer shares the Console's origin), ADR 095 §9 row 3; called "a policy topic" by the owner | Not built. Today every authorization runs a sign-in flow and no session alone answers it (ADR 095 §9) | none | The same trade-off as row 1. A script on the Console origin holds the session, so a fresh proof is the gate a hijacked session lacks | new `auth.consent.give` | `max_sign_in_age` int, seconds, same bound and context builder as row 1 | gate |
| 5 | How long a remembered consent lasts | ADR 082 amendment "remembered consent", open point at its end | `apps/api/internal/domain/consent.go:18` (`ConsentTTL`), applied at `internal/service/flow_auth_request.go:239` | 90 days from the last answer | The owner asked to revisit it. Consumer apps want longer, regulated ones shorter | new `auth.consent.reuse` (the step is skipped) | `max_age` int, days | gate, looser |
| 6 | Whether using a remembered consent renews it | same | same (not renewed) | no renewal | Google-style grants are kept by use | `auth.consent.reuse` | `max_idle` int, days: a second, idle bound counted from the last skip, next to `max_age` counted from the last answer. Two rules, one setting each, no rule reading both | gate |
| 7 | OAuth grant idle expiry | ADR 037, ADR 082 §7 | `internal/domain/refresh_grant.go:20` (`RefreshTokenTTL`), restarted by each rotation | 14 days unused | Lasting grants (owner's choice, Google-style) want longer; regulated ones shorter | new `auth.grant.refresh` | `max_idle` int, days | gate, looser |
| 8 | OAuth grant absolute expiry | ADR 082 §7 | not coded (the session bounds it today) | none beyond the session | Needed once row 9 lets a grant outlive its session | `auth.grant.refresh` | `max_age` int, days | gate |
| 9 | Whether a grant outlives the session it was approved in | ADR 082 §7, §9; ADR 092 §8 "A grant that outlives its session" | `refresh_grant.go:60-62`; `internal/service/refresh_grant.go:286-289`, `:398-402` | never | The owner chose lasting grants, revocable by the person. A connected agent now re-signs-in daily | `auth.grant.refresh` | `outlive_session` bool; the context builder reports `session_active`, the rule is `session_active \|\| config.outlive_session`. **Floor:** a client nobody vouched for stays bound to its session (ADR 082 §9), so the builder always reports `true` for it | gate, looser |
| 10 | What a password set ends: PATs | ADR 095 §3, §9 | `internal/service/user.go:1561` | ends them (platform project only) | Some prefer to keep automation running and revoke by hand | `auth.factor.password.set` | `ends_personal_access_tokens` bool | effect |
| 11 | What a password set ends: consents and grants | ADR 082 amendment, last bullets | `internal/service/user.go:1166` (`endConsentsAction`) | ends them (`setUserPassword`) | ADR 082 says "projects will not all want the same" | `auth.factor.password.set` | `ends_grants` bool | effect |
| 12 | What a password set ends: sessions | ADR 095 §9 row 1 | not coded | sessions survive | The usual takeover answer ends them; some products keep the current device signed in | `auth.factor.password.set` | `ends_sessions` enum `none`, `others`, `all` | effect |
| 13 | Session absolute lifetime | ADR 072 §1, §4 | `internal/domain/session.go:21`; `session.default_ttl`, `session.max_ttl` (`cmd/server/server.go:1022-1023`) | 24 h, server-wide; at most 720 h | Per project; the Console wants its own (ADR 072 §4) | a project setting (ADR 072 §4) or an effect of a new `auth.session.create` | `max_age` int, seconds, bounded by `session.max_ttl` | effect |
| 14 | Session idle timeout | ADR 072 §1-3 (Proposed) | not built | none | NIST recommends 1 h at AAL2 | same as row 13 | `max_idle` int, seconds | effect (or a gate on each use) |
| 15 | Loopback clients on the platform issuer | ADR 082 §9, `auth.client.admit` | admitted, asked each time (`internal/service/flow_auth_request.go:89`, `:185-201`) | admitted | Some operators want no local agents at all | `auth.client.admit` | `admit_loopback` bool (left out means admitted, which matches today) | gate |
| 16 | Which scopes an unvouched client may ask for | ADR 082 §9, ADR 092 §8 | not coded: every scope may be asked; deletes start unticked (`flow_auth_request.go:130`) | all | The narrowest answer depends on the operator | `auth.client.admit` | `unvouched_scopes` list, at most 64 scopes of at most 64 bytes | gate |
| 17 | Host patterns for client documents | ADR 082 §9, ADR 092 §8 | hosts matched whole (`internal/service/client_admission_policy.go`) | whole hosts only | A vendor with many subdomains | `auth.client.admit` | `document_host_suffixes` list; rule `document_host_suffixes.exists(s, document_host.endsWith("." + s))` | gate |
| 18 | Notify the person when a PAT or a lasting grant is created | ADR 095 Risks, "telling the owner" | not built; no sender exists | no notice | Some want email, some an in-Console notice, some nothing | `personal_access_token.create`, `auth.consent.give` | `notify` enum `none`, `email`, `console` | effect; needs a sender first |
| 19 | How long an MCP destructive call's "yes" counts | ADR 092 §6 | `internal/mcp/handler.go:1006` (`confirmationValidity`) | 5 min | Mild: readers and slow reviewers. Low demand | new `mcp.call.confirm`, or leave fixed | `max_age` int, seconds, 30..300 | gate |
| 20 | Consent skip for assured clients | ADR 082 amendment | `oauth.consent_skip` (`cmd/server/server.go:1053`) | on | Server-wide today; a customer may want consent every time | `auth.consent.reuse` | covered by `max_age: 0`, so no setting of its own | gate |
| 21 | Access token lifetime | ADR 037, ADR 082 §7 | `internal/domain/auth_request.go:23` (`AccessTokenTTL`) | 5 min, capped by the session | Commonly configurable elsewhere; short is a revocation property here, since access tokens are not stored | keep fixed for now; `auth.grant.refresh` `access_token_max_age` if asked | int, seconds, at most 5 min (tighten only) | gate |
| 22 | Invitation link lifetime | ADR 086 | `internal/domain/invitation.go:6` | 72 h | A bearer link granting a role; some want 24 h, some a week | new `invitation.create` | `max_age` int, hours | gate, looser |
| 23 | Previous client secret overlap on rotation | ADR 092 Risks | `internal/domain/application.go:174` | 24 h | Ops teams want longer windows | none yet (the caller picks `keep_one_day` or `revoke`) | — | — |
| 24 | Passkey user verification and attestation | ADR 013, ADR 056 | `internal/flowengine/state_machine.go:330`; `internal/domain/user_passkey.go:497-500` | UV `preferred`, attestation `none` | Enterprises require UV, some want attestation | new `auth.factor.passkey.enroll` / `auth.check` | `user_verification` enum `preferred`, `required`; `attestation` enum `none`, `direct` | gate |
| 25 | Failed-attempt limits and lockout | ADR 078 §4, ADR 088 | not enforced (`internal/domain/auth_check.go:68-76` counts only) | none | PCI's ten attempts and thirty minutes | `auth.check` (ADR 078 §4) | int counts bounded by the guard | gate; needs a guard first |
| 26 | Project secrets do not expire | ADR 036 | `internal/domain/project.go:129-143` | no expiry | Rotation mandates | later, with ADR 036's planes | — | — |

### Floors: fixed on purpose

These rules guard correctness or isolation. A setting would only let a project
weaken them, so they stay in the domain.

| Rule | Where | Why it is a floor |
|---|---|---|
| A client nobody vouched for has tokens that end with the session | ADR 082 §9; `refresh_grant.go:60-62` | It is the reason the platform issuer needs no login-only host. Row 9 may loosen it only for vouched clients |
| Consent on every request for loopback, private-use scheme and `http` clients; delete scopes start unticked; credential-returning scopes are never remembered | ADR 082 amendment; `flow_auth_request.go:130`, `:165-173`, `:201` | RFC 8252 §8.6: the client's identity cannot be assured |
| What counts as "on the device" (loopback, `localhost`, trailing dot, numeric last label) | `flow_auth_request.go:185` | A browser's reading of a host is not a preference |
| PKCE S256 for public clients, required `state`, exact redirect match, https or loopback `http` | `internal/oauth/authorize.go:343-368`; `internal/domain/application.go:587-601` | Protocol correctness |
| Authorization code: 1 min, single use; refresh reuse grace 1 min | `auth_request.go:21`; `refresh_grant.go:26` | Replay windows |
| Client document fetch: public addresses, no redirects, size and time limits | ADR 061; `internal/service/client_document.go:25-37` | SSRF |
| Old MCP clients cannot be asked, so a destructive call is refused | ADR 092 §6; `claude/mcp-old-client-refusal` (owner: "no fallback") | Without the question there is no second guard |
| Auth attempt 15 min, anonymous session 10 min, flow cookie 10 min, passkey challenge 5 min, proof of work 5 min | `internal/domain/auth_attempt.go:117`, `:122`; `session.go:16`; `internal/api/flow_cookie.go:14`; `internal/crypto/pow/protocol.go:16` | Ceremony windows, not policy |
| Password cap 64, history depth 4, hash limits | `internal/domain/user_password.go:18-20`; `password_hasher.limits` | Already technical bounds of `auth.factor.password.set` |
| Sign-up proof of work and per-flow limits | `internal/service/signup_protection.go:30-31` | ADR 078 §4: a policy tightens the guard and never replaces it |

## What adding a setting costs today

Measured on the merged pull requests:

| Change | Pull request | Files | Lines |
|---|---|---|---|
| Engine: a setting may hold a list | #3496 | 10 | +373 / −21 |
| New operation `auth.client.admit`, one setting | #3499 | 82 | +6228 / −169 |
| New operation `user.create`, one setting, written by setup | #2839 | 87 | +5580 / −222 |

The cost of a **new operation** is mostly fixed and does not depend on how many
settings it has. In #3499 and #2839, roughly a quarter of the files are
OpenAPI source: the operation enum and nine unions (policy, publish request,
evaluate request and response, the test schema), plus six new per-operation
schema files. Another tenth is generated code (the bundle and the `oas_*`
files in the server and in `packages/go`). About a quarter is tests. The
rest is:

- the template, its test and the compat record;
- a context builder and gate in `internal/service`;
- the evaluate endpoint and the platform deploy;
- the CLI (`policy test`, its types, `SKILL.md`);
- the Console's policy rows;
- `packages/config` schemas and `api-mock`;
- the catalog and a changeset.

Only about 10 to 12 of those files are hand-written Go.

A **new setting on an existing operation** skips the unions and the new
schema files. It touches:

- the template, the compat record and the template test;
- one property in `<op>-config.yaml`, then a regeneration;
- the context builder, if it needs a new derived value, and its test;
- the catalog row;
- the Console row and the `packages/config` schema, where they list settings;
- a changeset.

That is an estimate of 15 to 25 files and a few hundred hand-written lines,
not measured on a pull request.

**Grouping is therefore much cheaper than one operation per rule**, and ADR 066
already points that way: the unit is the operation, not the rule. ADR 066
rejects both "one resource per control" and "group by subject". So group by
the operation that makes the decision, not by topic. The 26 rows above
collapse into these operations:

- three existing ones: `auth.client.admit`, `auth.factor.password.set`, and
  `auth.check` once its guard exists;
- five new ones: `personal_access_token.create`, `auth.consent.give`,
  `auth.consent.reuse`, `auth.grant.refresh`, `invitation.create`.

Five new operations cost about five times 80 files. One operation per rule
would cost about twenty times. If the per-operation cost becomes the
bottleneck, the OpenAPI unions could be generated from the templates. That
would remove most of the fixed cost, but it is a separate change.

## Recommended order

1. **`personal_access_token.create`**: `max_sign_in_age`, `max_lifetime`,
   `max_live` (rows 1 to 3). All three are gates and already constants whose
   comments promise a setting. The work is platform-only, so the default comes
   from server config through `platform.EnsureDeployed`, as
   `auth.client.admit` does. No ADR 066 amendment is needed. Its context
   builder (the newest credential verification of the session) is the one
   step 2 reuses.
2. **`auth.consent.give`**: `max_sign_in_age` (row 4). This is the one
   security gap on the list: the platform issuer shares the Console's origin,
   and a lasting grant multiplies what a hijacked session can take. Build it
   with a 15-minute default, the same as PATs, and the same context builder.
3. **`auth.client.admit`**: `admit_loopback`, `unvouched_scopes`,
   `document_host_suffixes` (rows 15 to 17). This extends an existing
   operation, so it is the cheap case. ADR 082 §9 and ADR 092 §8 already list
   these as "not settings yet".
4. **`auth.grant.refresh`**: `max_idle`, `max_age`, `outlive_session`
   (rows 7 to 9), the lasting grants the owner chose. It needs decision 1,
   because `outlive_session` and a longer `max_idle` loosen today's rule. It
   reaches customer projects as soon as their issuers serve third-party
   clients.
5. **`auth.consent.reuse`**: `max_age`, `max_idle` (rows 5, 6, 20), which
   settles the 90-day open point. It also needs decision 1. Do it with step 4,
   since a consent and a grant that expire on different schedules confuse
   people.
6. **The ADR 066 amendment for effect settings (decision 2)**, then
   `auth.factor.password.set` `ends_*` (rows 10 to 12) and session lifetimes
   (rows 13 and 14, with ADR 072 §4).
7. **Later, when their prerequisites exist:**
   - notifications (row 18) need a sender;
   - lockout (row 25) needs ADR 078's `auth.check` guard;
   - passkey requirements (row 24);
   - invitations (row 22);
   - the MCP confirmation window (row 19);
   - project secret expiry (row 26).

Until each step lands, the rule holds: the default stays as coded, the ADR
names it as a setting for this work, and nothing further is hard-coded on top.
