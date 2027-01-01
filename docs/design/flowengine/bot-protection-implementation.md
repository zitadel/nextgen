# Minimal signup proof of work

> **Status:** Implemented for every account `createSignUp` creates, with a
> password or with a passkey.
> The protocol identifier remains provisional: `zitadel_pow_poc_v1`.

`createSignUp` without `attributes` answers what a sign-up page has to show,
with the public puzzle under `captcha.challenge`. The server asks for the
solution before it creates an account, whatever the page draws, so editing a
template cannot remove enforcement. The project's `sign_up` policy chooses the
challenge: `zitadel_pow`, the default, is this one, and `turnstile` is the
project's own Cloudflare Turnstile. There is no provider registry.

## Request path

1. The first `createSignUp` call starts an attempt and issues its challenge,
   with a five-minute lifetime. The answer carries only the public puzzle and
   the `attempt_id` it belongs to.
2. `<zitadel-login>` starts to solve the puzzle through native asynchronous Web
   Crypto while the person fills in the form. The loading state covers what is
   left when they submit. The second `createSignUp` call sends the full proof as
   the JSON string `captcha`, with the `attempt_id`.
3. The server verifies and atomically consumes the proof before it looks up
   whether an account exists, hashes the password or creates the user.
4. Only one concurrent call can consume it. A failed creation still spends the
   proof, and a retry needs another challenge. A refused property or password
   comes before consumption and leaves the pending challenge usable.

A proof authorizes one try at creating an account, on one attempt of one
project. It does not prove humanity, authenticate a user, or bind a password
chosen after issuance. It is never an authentication factor. Missing, malformed,
expired and spent proofs return `403 sign_up.captcha_refused`; the client asks
for a new challenge and retries.

## Fixed initial costs and limits

PBKDF2-HMAC-SHA256 is the default and only enabled algorithm. Signup uses
`pbkdf2_sha256_5000_l1`: 5,000 iterations per trial and at most 512 trials. Each
trial derives 32 bytes from `nonce || uint32_be(counter)` with a 16-byte salt.
The client matches the published first 16 bytes and sends the entire derived key.
The server issues with one KDF and verifies with a solution HMAC, without running a KDF.

The crypto core retains profiles for 512, 1,024, 2,048 and 4,096 trials. The live
signup path and browser solver enable level one only. Unknown profiles fail
closed; adding an algorithm later requires a new supported profile and solver.
No client-selected iteration or memory parameters are accepted.

Each attempt has a fixed one-minute budget of **10 issuance attempts** and **20
proof submissions**, committed before cryptographic work. A malformed proof is
refused before the budget and spends none of it. Exhaustion also returns
`403 sign_up.captcha_refused`: the budget is the attempt's own, so a new sign-up
helps. Refreshing a reusable challenge is free. Replicas share
the counters; exhausting one attempt cannot exhaust another one's allowance.
Concurrent issuers may each spend an issuance attempt but return the same puzzle.
These are retry limits, not a defense against creating new attempts. Deployments
must apply ingress request limits for that attack; this implementation does not
trust forwarded IP headers or impose a shared signup quota on a project.

## Persistence and secrets

SQLite and PostgreSQL store pending challenges and per-attempt counters.
Only the attempt's counter row is locked for issuance and consumption; the project's
parent row is never explicitly locked. Compare-and-delete consumes a proof once,
with expiry sampled after the attempt's lock. Issuance and consumption emit audit
events in their transactions. One issuance in 16 also removes the project's expired
challenges and counters inactive for an hour, so concurrent signups in a project
rarely run the same delete. A failed sweep is logged and never fails the issuance.
Projects retain expired rows until a sampled issuance or project deletion. There is
no new background worker.

Each challenge has a random 256-bit solution HMAC key. The server encrypts this
key and the verifier body with the existing project secret crypter. JWE supplies
stored-parameter authentication, so no second parameter MAC/key is needed.
The public puzzle is stored separately and refreshes require no decryption.
The JWE key ID supports verification after key rotation. Cookie/password keys
are not reused. Resource IDs come from the storage dialect. PBKDF2, randomness
and key-service calls stay outside retryable database transactions.

The browser solver has a 512-trial bound and a monotonic 30-second deadline; server time alone decides expiry. It
cancels when the component disconnects, uses no third-party script, WASM or
worker bundle, and requires Web Crypto on a secure origin. Headless clients must
implement the same challenge/proof exchange; a client without a solver receives
the captcha refusal.

A sign-up without a password checks the proof first and answers with the passkey
ceremony after it, so a failed check leaves no passkey behind for an account
that was never made. The account itself is created with its passkey
([ADR 103](../../adrs/103-sign-in-calls-for-an-app-drawn-login.md)).

## Scope and verification

CEL, ten free attempts followed by increasing costs, Cloud BotID, algorithm
configuration, and protection for SSO signup are deferred.
Passwap remains the password-hashing library; it is not needed for these fixed
protocol KDF parameters. There is no ALTCHA library or hosted service dependency.
Mobile calibration and attacker economics remain unvalidated.

`turbo run test:pow --filter=@zitadel/server` checks the Go core and independent Web Crypto vectors.
Portable storage tests cover atomic replay rejection, project and attempt
isolation, expiry and per-attempt quotas. HTTP tests cover signup refusal,
acceptance and proof replay. Component tests exercise the signup exchange; Chromium tests check the
solver against the same [public MIT vectors](testdata/README.md).

Solver failures and refused proofs preserve the form; a server fault uses the
existing error screen. A refused proof is solved once more before the person
hears about it. A solved proof is reused while its challenge remains current, so
correcting a policy-rejected password does not require another solve.
