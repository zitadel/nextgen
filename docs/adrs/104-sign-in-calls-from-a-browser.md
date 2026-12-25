# ADR 104: Sign-in Calls From a Browser, and No Stored Flows

> **Status:** Proposed
> **Date:** 2026-12-23
> **Context:** [ADR 103](103-sign-in-calls-for-an-app-drawn-login.md) gave an
> app's server three calls to sign people in, and decided that stored login
> flows go once those calls cover the same sign-ins. This decides the missing
> parts: who may call from a browser, and what the calls still have to answer.
> **Amends:** [ADR 103](103-sign-in-calls-for-an-app-drawn-login.md) §2 (only
> the app's server calls) and §6 (the stored flows stay for now),
> [ADR 036](036-api-credential-planes.md) (a public operation with no key),
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md) §8, §9 and §11
> (`POST /flows` becomes `createSignIn`)
> **Related:** [ADR 019](019-captcha-gate-and-bot-signals.md),
> [ADR 078](078-abuse-prevention-in-layers.md),
> [ADR 097](097-authentication-requirements.md),
> [#560](https://github.com/zitadel/nextgen/issues/560)

## Context

`<zitadel-login>` runs in the browser. It walks a stored flow today, through
operations that need no credential. To put it on the calls of ADR 103, those
calls have to answer a browser as well, and a browser can hold no secret.

What the flow operations rely on today works, and none of it is a property of
flows: the request's `Origin` has to be one of the project's, a cookie ties the
sign-in to one browser, and the browser gets a one-time handoff token, never
the session token. This keeps all three.

## Decision

### 1. One operation, two callers

`createSignIn`, `verifySignIn` and `createSignUp` take a call with the project
secret, or one without any credential. A credential that is sent and wrong is a
`401`; it never falls back to the second kind. The publishable key is no such
credential: every page may show it, so a call that sends it counts as one
without any.

| | With the secret (an app's server) | Without (a browser) |
|---|---|---|
| Where the login page runs | `origin` in the body | the `Origin` header; `origin` in the body is refused |
| Who the visitor is | `client` in the body | the connection; `client` in the body is refused |
| What continues a sign-in | the attempt's id | the attempt's id and its cookie |
| What a finished sign-in answers | the session and its token | a handoff token, for one exchange |
| An existing session | `session_token` in the body | the session cookie, which answers another app's request (§5) and continues only with `continue_session` (§6) |

The rules of the project apply to both alike. A browser never gets a method, a
field or an answer that a server would not get.

### 2. What a call without the secret has to pass

1. **The origin.** The `Origin` header must be one the project lists, checked
   on every call, not only the first
   ([ADR 036](036-api-credential-planes.md), amendments of 2026-10-31). This
   keeps another website from running a sign-in on its visitors. It stops no
   script: a program sends any header it likes. Against those there is the
   captcha of a sign-up, and what limits requests (point 5).
2. **The browser.** The first answer sets a cookie for this one sign-in:
   `HttpOnly`, `SameSite=Strict`, `Secure`, `Path=/`, with the `__Host-` prefix
   except on `http://localhost`. It is named after the attempt and holds the
   attempt's and the project's id, sealed with the project's cookie key.
   Without the matching cookie the attempt does not exist
   (`404`), and to the attempt operations it never does. So an attempt's id is
   no credential: seen in a log or a URL, it opens nothing.
3. **The number of cookies.** A browser keeps at most three; starting a fourth
   sign-in ends the oldest, as with flows.
4. **The captcha.** Before a sign-up says that an email is taken, the captcha
   is solved. This is ADR 103 §3, unchanged.
5. **The limits.** The server counts no requests, for these calls as for the
   flow operations today. What limits them by address is the edge in front of it
   ([ADR 078](078-abuse-prevention-in-layers.md) §2).

### 3. What a browser never gets

- **The session token.** The answer carries `handoff_token` instead. The page
  posts it to its own origin, where the SDK's middleware exchanges it and sets
  the session cookie, as today. It works once and for a short time.
- **The session.** `session` is left out as well. The page asks for it once
  signed in.
- **More about an account than a server gets.** ADR 103 §3 holds for both.

### 4. The actions that are missing

The answer's list of `actions` gets four entries. Each stands for a step a
stored flow had.

| Action | When | The page sends |
|---|---|---|
| `redirect` | One per provider the user schema lists | the provider it was, and where to come back to; the answer has the address to go to |
| `collect` | The provider did not say something the user schema requires | the missing fields |
| `consent` | Another app asked for the sign-in and needs the person's yes | yes with the scopes, or no |
| `skip` | The person has done enough, and the other actions are an offer | that they skip it |

**An app says what it can draw.** `createSignIn` and `createSignUp` take `can`,
the list of actions the page has screens for. It is remembered with the
sign-in. Without it, the page gets `password`, `passkey` and
`passkey_register`, and nothing else. When none of the actions that would
finish the sign-in is in the list, the call refuses with
`sign_in.action_not_supported` and names them. It never signs the person in
with less. A sign-up is refused like this before its account exists:
when the project requires a second factor and the page cannot set up a passkey,
the first call already says so.

**An offer.** Somebody who signed in with a password and has no passkey is
offered one before the sign-in ends, when the page lists `skip` and
`passkey_register` and the user schema has passkeys on. A second factor the
project requires is no offer, so its answer has no `skip`, and a call that
sends one is refused.

**Why it asks.** Once somebody is known, an answer that asks for more says why
(`reason`): a second factor, an account that exists already, or a session whose
person proves again that it is them. The actions alone look the same, and a
page needs other words for each.

**A provider's account and an existing one.** A provider that returns an email
that an account already has signs nobody in. The sign-in is tied to that
account, and the person proves it with one of its own methods. This is the
flow's rule of today, and so is what follows from it: the provider is not
attached to the account, so the next sign-in with it asks again. Attaching one
is for a person who is signed in, and not part of this.

**An answer about the provider comes once.** A provider that failed, or a
person who said no there, is an error on the next `verifySignIn`. The call
after it answers the actions again.

**The way back from a provider.** `return_to` has to be on the origin the
sign-in started from. A second cookie, the one that exists today, ties the
provider's answer to the browser that left. Without it, someone could send a
visitor to a provider and collect that visitor's sign-in. A browser's own call
gets the cookie set. An app's server gets it in `set_cookie` and has to pass it
on; a server that forgets gets no sign-in, not an unprotected one.

### 5. Another app's sign-in request

`createSignIn` and `createSignUp` take `auth_request_id`. The rules of ADR 081
§8 and §9 move over as they are: the cookie that binds the request to the
browser, `prompt`, `max_age` and `login_hint`, a live session that answers at
once when the authentication policy is met, and `prompt=none`.

- A browser proves the request is its own with the cookie. An app's server
  passes that cookie's value on as `auth_request_binding`, and the token of the
  session the person has already as `session_token`.
- The answer names the client that asks (`requested_by`) for the page to show,
  and what that client wants the page to open with (`start_with`): a sign-up,
  or a provider without a click.
- A finished sign-in carries `redirect_to`, the client's registered address
  with the code or the refusal. The server computes it. No call takes a target
  for it.
- `consent` is an action like the others. A page that cannot draw it
  (`can`, §4) gets a refusal, never a skipped consent.
- A request that a live session answers, or that forbids a page, starts no
  attempt. Its answer is `redirect_to` alone, without an `attempt_id`.

### 6. A person who is signed in already

A page can start a sign-in on an existing session, to meet a stricter rule or to
prove a credential again (`max_age`, in seconds). An app's server names the
session with `session_token`. A browser sends its session cookie with every call,
so the page says that it means it with `continue_session`. Without that, a
person who opens the login page signs in anew. `actions`
then lists only what is missing. The session has to be active, and the sign-in
ends in the same session, with a new token. A proof of another person's account
is refused.

Whoever holds a signed-in browser has proven nothing yet. Before such a sign-in
adds a passkey, the person proves a credential again (ADR 097 §4.3).

The same holds for a session at a provider, which may send a person back
without asking them for anything. A provider sign-in counts for a new passkey
only when the provider's `auth_time` is in this sign-in, or when it created the
account (ADR 097 §4.5). Otherwise the answer offers that provider again, with
the reason `proof_again`, and the server sends `max_age=0`, as it does whenever a
known person proves themselves at a provider. Another provider account is
refused with `sign_in.provider_account_mismatch`. When the provider still does
not say that the person signed in just now, the call refuses with
`att.unmet_authentication_requirements`, once, and records it. For the page's own
`max_age` a provider sign-in counts from the return, as sessions count it today.
ADR 097 §4.5, rule 4, wants the provider's `auth_time` there too, which is not
built for either.

### 7. What a sign-up asks for comes from the user schema

`createSignUp` without `attributes` answers `fields` as well. The user schema
names them at its root, in the order the page shows them:

```json
"x-identifier": "email",
"x-sign-up": ["email", "given_name", "accept_terms"]
```

An attribute the schema requires is asked for even when the list leaves it
out. Each field carries what a page needs to draw it: name, type, whether it is
required, and the allowed values. The list takes the place of the fields a
flow's registration step had. It is a list at the root, as `x-display` is, and
not a mark on each attribute, because a stored schema keeps no order of its
attributes.

### 8. A sign-in keeps the settings it started with

The attempt remembers the release it started on, as a flow did. A change of
the settings applies to the next sign-in and never moves the ground under one
that is running. The release is still held to be active: a revoked one ends
its sign-ins.

### 9. What a page needs when it opens

The project's branding, with its template and texts, is part of a browser's
first answer, so the login needs no second request before it can draw. A page
that was loaded again, or that the person came back to from a provider, calls
`verifySignIn` without a proof and gets it there. An app's server does not get
it: it draws its own pages.

Both answers also say whether strangers may create an account (`sign_up_open`),
for either caller. A page shows its link to the sign-up only then.

### 10. Stored flows end

With this, the calls cover what a stored flow did. The flow operations, the
engine, the flow files in `.zitadel/flows`, the flow pages of the Console and
the flow fields of releases are deleted. `<zitadel-login>` keeps its tag, its
templates and its texts, and asks the calls instead of a flow.

What a flow decided, and where it is decided now:

| A flow said | Now |
|---|---|
| Which methods the page offers | the user schema and the policies |
| Which providers it offers | the user schema, `x-auth-methods.sso.providers` |
| Which fields a sign-up asks for | the user schema (§7) |
| Whether strangers may sign up | the `sign_up` policy, `open` |
| Which captcha a sign-up asks | the `sign_up` policy, `challenge` |
| Whether a second factor is asked | the `authentication` policy |
| The order of the screens, one page or two | an option of `<zitadel-login>`; it changes the look, never a rule |
| Where the person lands afterwards | an attribute of `<zitadel-login>`, or the app |
| A step of the customer's own | a page in the customer's app, after the sign-in |

There is no translation of old flow files. The product is before 1.0 and the
cloud can be reset. One flow needs a second look by hand: a project that closed
its sign-up by leaving `register` out of its flow is open without the flow. It
has to set `"open": false` in its `sign_up` policy, so the CLI refuses to deploy
while a project still has flow files, and says this.

## Consequences

- One set of rules for every login: ours, one an agent drew, and one in Go.
- An attempt's id without its cookie opens nothing in a browser. With the
  secret it does, as before: the app's server is trusted to keep it to its
  visitor.
- Guessing passwords becomes no easier and no harder than with flows. Nothing
  limits the tries per account in either
  ([#1356](https://github.com/zitadel/nextgen/issues/1356)). The limit belongs
  in the attempt, so it covers both callers once it exists.
- Calls from a browser leave more attempts that nobody finishes. The
  `sessions.gc` job deletes them an hour after they started (ADR 103,
  Consequences).
- A customer cannot put a step between two of ours any more. What they need
  there is a page after the sign-in, or their own login on the calls.

## Alternatives considered

- **Separate operations for the browser.** Two sets with the same body, the
  same errors and one difference in the answer. Every later action would be
  added twice, and one of the two would lag.
- **The publishable key as the browser's credential** (ADR 036). It names the
  project, which the path already does, and it is public by design. It would
  add a header and no protection. If a project later wants a key it can rotate,
  the calls can ask for one without a new shape.
- **An attempt secret in the answer instead of a cookie.** A script on the page
  could read it and send it elsewhere. A cookie it cannot read costs nothing
  more, since the login already runs on the app's own origin.
- **Return the session token to the browser.** Every script on the page could
  take the session with it. ADR 036 rules it out for every surface.
- **Keep the engine with one built-in flow.** Fewer lines change today. Every
  later rule would still have to work in two places.
