# Send email: verification codes and password resets

## Where mail goes

An unclaimed project, and a claimed one whose login config has no `email`,
sends nothing: every message lands in its dev inbox. `listDevMessages` reads
it, newest first, for 24 hours; each message carries its `code` or `link`, so
you can finish a flow you are testing without a mailbox.

To send real mail, store the provider's secret with `setVariables`
(`secret: true`), then set `email` in one `applyLoginConfig`:

```json
{"set": {"email": {"provider": "resend", "from": "Shop <no-reply@shop.example>",
  "api_key": "${{ RESEND_API_KEY }}"}}}
```

For SMTP: `"provider": "smtp"` and `"smtp": {"host": "smtp.example.com",
"port": 587, "username": "${{ SMTP_USER }}", "password": "${{ SMTP_PASSWORD }}"}`.
Port 465 is TLS from the start; any other port must offer STARTTLS. Ask the
user for the key; never invent one. Every message writes `email.sent` or
`email.failed` (with `reason`) to the project's events.

## Verify the email at sign-up

A new project's flow has this step already, after `register-password`. For
another flow, add a step after the step whose `on_success` is
`create_user`, with one action of kind `email_code`, and route the sign-up
step to it:

```json
{"name": "verify", "actions": [{"name": "verify", "kind": "email_code"}],
 "transitions": {"verify": {"target": "done"}}}
```

The code (6 digits, 10 minutes, 5 tries) is mailed as the flow enters the
step, whose `challenge` has `method: "email_code"`. The client submits the
action with `challenge_response: {"method": "email_code", "proof": {"code":
"123456"}}`. A wrong code answers `error.code_invalid` and keeps the step; a
spent one `error.code_expired`. The action without a proof sends a new code
once `options.resend_after` seconds have passed. The right code marks the
user's email as verified.

## Reset a forgotten password

A flow with the `recovery` purpose. A user whose password is forgotten
proves the mailbox of their verified email, and the code of their
authenticator app if they have one (ADR 097 §4.4); then `set_password` sets
the new password and signs them in.

A new project's flow has these steps in its sign-in flow: the password step's
`recover` action (kind `navigate`, transition `{"purpose": "recovery"}`)
switches to `forgot`, whose `sign_in` action returns. The login component
shows an action named `recover` as "Forgot password?" on the password field.
The flow below is the same steps on their own, for a flow of your own.

```mermaid
flowchart TD
  forgot["forgot: email field, action send (email_code)"]
  forgot -->|"known user with a verified email"| mail["code mailed"]
  forgot -->|"unknown or unverified address"| blind["same step, nothing mailed"]
  mail --> code{"code entered"}
  blind --> code
  code -->|wrong| forgot
  code -->|"right, user has an authenticator app"| totp["totp: action check (totp)"]
  code -->|"right, no authenticator app"| newpw
  totp -->|right| newpw["new_password: on_success set_password"]
  newpw --> done["done: signed in"]
```

```json
{"name": "password-reset", "user_schema": "<objectType>",
 "purposes": {"recovery": "forgot"},
 "steps": [
  {"name": "forgot", "fields": ["email"],
   "actions": [{"name": "send", "kind": "email_code"}],
   "transitions": {"send": {"target": "new_password"},
                   "totp_required": {"target": "totp"}}},
  {"name": "totp", "actions": [{"name": "check", "kind": "totp"}],
   "transitions": {"check": {"target": "new_password"}}},
  {"name": "new_password", "fields": ["x-auth-methods#password"],
   "on_success": "set_password",
   "actions": [{"name": "submit", "kind": "submit"}],
   "transitions": {"submit": {"target": "done"}}},
  {"name": "done", "complete": "show"}]}
```

- Keep the email field and the `email_code` action on one step: an address
  with no account then shows the same code step, and nothing tells it apart.
- The code goes only to an email the user verified. Users created before
  verification existed need a verified email first.
- The `send` action answers after the same 1.5 seconds whether a mail goes
  out or not, and a provider failure is only logged (`email.failed`), so
  neither the time nor an error tells addresses apart.
- Without the `totp_required` transition, a user with an authenticator app
  stops on `error.totp_required`. `set_password` refuses a password before
  the code, and for a user who has passkeys and no password, with
  `error.recovery_required`.
- Start the flow with `purpose: "recovery"` and link to it from the sign-in
  page as "Forgot password?".
- Keep the step and action names above (`verify`/`verify`, `forgot`/`send`,
  `totp`/`check`, `new_password`/`submit`): the login component ships their
  titles, descriptions and buttons in en/de/it. Any other name shows raw keys
  such as `<step>.title` until the app passes them in the login component's
  `locales`.
- Mark the code action `primary: true` when the step has no other action; it
  is labelled "Verify" on the code step either way.
