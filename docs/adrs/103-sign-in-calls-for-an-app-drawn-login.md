# ADR 103: Sign-in Calls for a Login the App Draws Itself

> **Status:** Proposed
> **Date:** 2026-12-22
> **Context:** People build their apps with coding agents, which draw a login
> page as easily as any other page. What such a page needs from Zitadel is the
> rules and the accounts, not the screens.
> **Amends:** [ADR 019](019-captcha-gate-and-bot-signals.md) (a project's own
> captcha, for these calls only)
> **Related:** [ADR 010](010-session-auth-attempt-check-model.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 066](066-operation-policies.md),
> [ADR 078](078-abuse-prevention-in-layers.md),
> [ADR 097](097-authentication-requirements.md)

## Context

An app that draws its own login had two ways in:

- **The flow API.** The app walks a stored flow step by step, so Zitadel
  decides the order of the screens. That fits a login Zitadel draws. An app
  with its own screens has to keep a stored flow beside them, in step.
- **The authentication attempts API.** The parts a flow is made of: a password
  sign-in takes seven calls, a sign-up ten, and nothing in them applies the
  sign-up policy.

A test on 2026-12-22 gave 20 fresh coding agents, ten in Go and ten in
Next.js, a small app, the calls below and a short instruction. Then the project
switched on the second factor without touching the apps. All 20 logins still
worked, because the pages draw what the answer says.

## Decision

### 1. Three calls, one answer

| Call | What it does |
|---|---|
| `createSignIn` | Starts a sign-in, with the proof when the app has one already |
| `verifySignIn` | Sends the next proof |
| `createSignUp` | Creates the account of a stranger and signs them in |

Each answers the same shape: `state`, the methods the project allows, the ones
this person still misses, the prompt for the browser, and the session once
`state` is `done`. No answer names a screen. A rule of the project shows up in
the answer, never as something the app has to know.

The calls add no rule of their own. They run an authentication attempt
([ADR 010](010-session-auth-attempt-check-model.md)), so policies, events and
sessions are those of a flow. They need no stored flow; the release still pins
the user schemas and the policies.

### 2. The app's server calls, with the project secret

The calls take the permission `auth_attempt.write`, which only a project
secret or a delegated service holds. The server passes the visitor's address
and user agent on in `client`; the events carry them in place of the server's
own. They are the app's claim about its visitor, so no limit may trust them
alone.

A call from the browser needs a credential made for browsers and limits per
visitor. That is a later decision ([#560](https://github.com/zitadel/nextgen/issues/560)).

### 3. An answer tells a stranger nothing

A wrong password and an unknown identifier get the same `403`, and take about
as long. Before a first proof, the answer is the same for everyone: `allowed`
lists what the project offers, never what this person has set up. `missing`
appears only after a proof succeeded.

One exception stays: a sign-up with a taken email says so, as the flow does,
and only after the captcha is solved.

### 4. A sign-up asks first, then creates

`createSignUp` without `attributes` answers what the page has to show: the
allowed methods and the captcha. With them, it creates the account. The order
inside is fixed: cheap checks, the captcha, then the lookups that tell whether
an account exists, then the password hash.

The captcha is the one the `sign_up` policy names:

- `zitadel_pow`, the default, is the flow's proof of work, bound to the
  attempt instead of the flow.
- `turnstile` is the customer's own Cloudflare Turnstile. The widget and the
  account are theirs, Zitadel checks the token with the secret key in the
  project variable `TURNSTILE_SECRET_KEY`. Without that key every sign-up is
  refused: a missing setting never opens the door.

A flow cannot show the Turnstile widget, so a release that has both is refused.

The policy also gets `open`. `false` refuses every sign-up, a flow's included,
and with it the account a flow creates when a stranger comes back from a
provider. People who already have an account still sign in that way.

### 5. A passkey-only account is created with its passkey

A sign-up without a password asks the browser to create a passkey first. The
account waits on the attempt, encrypted with the project's key, and the
`verifySignIn` that brings the passkey creates both in one transaction. So no
account exists without a way to sign in, and an abandoned sign-up creates none.

### 6. What this does not decide

The flow API and the login component stay and keep growing. Whether the calls
replace them is decided later, once the calls also cover sign-in through a
provider, a call from the browser and the answer to another app's OAuth
request.

## Consequences

- An app in any language signs people in with one call, two with a second
  factor. An SDK needs one thin function per call.
- There are two ways to build a login. A new sign-in rule has to work in both;
  it does when it lives in the authentication attempt or a policy, not in a
  flow step.
- Nothing limits how often one account's password is tried, in the flow or
  here ([#1356](https://github.com/zitadel/nextgen/issues/1356), [ADR 078](078-abuse-prevention-in-layers.md) §3).
  The limit belongs in the authentication attempt, so that both get it.
- Nothing deletes expired attempts, so an abandoned passkey sign-up leaves its
  encrypted account data on one. A sweep of expired attempts has to follow.

## Alternatives considered

- **Tell apps to use the authentication attempts API.** It stays for clients
  that need its parts. As the way to build a login it puts the order of the
  checks, and the sign-up rules, into every app.
- **Create the passkey-only account first, then its passkey.** Simpler, but an
  abandoned sign-up leaves an account nobody can sign in to, holding the email.
- **Let the app say it checked the captcha.** Then the rule holds only as long
  as every app keeps it, and Zitadel cannot see that a token was used twice.
