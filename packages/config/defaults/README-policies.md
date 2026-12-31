# `.zitadel/policies/`

This folder holds your project's policies: the rules Zitadel checks
before an operation runs. One file per policy, named after it, and
optionally a test file beside it (see [Testing a policy](#testing-a-policy)).
The guide [Set the password policy](https://preview.zitadel.com/docs/guides/password-policy)
walks through the settings.

`password.json` is the password policy, checked whenever a
password is set: at sign-up and through the API. `zitadel project create`
writes it with a minimum length of 15 characters:

``` json
{
  "$schema": "../meta/policy.json",
  "policy": "password",
  "config": { "min_length": 15 }
}
```

## Settings

Every setting is optional. A setting left out is off, and `"config": {}`
switches every rule off. For passwords, Zitadel has no default: what this
file sets is what applies.

| Setting | What it does | Bounds |
| --- | --- | --- |
| `min_length` | The fewest characters a new password may have, counted as Unicode code points after NFC normalization. | 1 to 64 |
| `max_length` | The most characters a new password may have. A password above 200 characters is refused either way, and so is one above 72 bytes in a project that hashes passwords with bcrypt. | `min_length` to 200 |
| `history_depth` | How many of the user's passwords, the current one included, a new one may not repeat. Checked only when users set their own password, which no sign-up or API call does yet: set it now, and it applies once users can change their own password. | 1 to 4 |

The bounds are technical limits, not recommendations.
[NIST SP 800-63B](https://pages.nist.gov/800-63-4/sp800-63b.html#passwordver)
asks for at least 15 characters when the password is the only factor, and at
least 8 when it is always used with a second one.

## The sign-up policy

`sign_up.json` is the sign-up policy, checked before a sign-up in your
login creates a user. `zitadel project create` writes it as Zitadel's default:

``` json
{
  "$schema": "../meta/policy.json",
  "policy": "sign_up",
  "config": { "challenge": "zitadel_pow" }
}
```

Every sign-up with a password or a passkey solves a proof of work in the
browser before Zitadel creates the user, and each sign-up flow is limited in
how often it can try. Zitadel applies both with or without this file, so
deleting it, or deploying `"config": {}`, protects sign-ups the same way. The
file shows that protection where you keep your other settings. Sign-ups through
a sign-in provider are not challenged: each needs an account at the provider.

| Setting | What it does | Values |
| --- | --- | --- |
| `open` | Whether strangers can create an account. `false` refuses every sign-up, whatever the login page shows, also one through a provider such as Google. A flow keeps showing its sign-up steps, so take them out too. Left out, sign-up is open. | `true` or `false` |
| `challenge` | The challenge a sign-up with a password or a passkey must solve before the user is created. | `zitadel_pow`, the built-in proof of work, or `turnstile`, your own Cloudflare Turnstile widget |

`turnstile` is for an app that draws its own login and signs people up with
`createSignUp`: put the widget's secret key in the project's secret variable
`TURNSTILE_SECRET_KEY`. A login flow cannot show the widget, so Zitadel refuses
a release that has both `turnstile` and a flow that signs people up.

Users your backend creates through the API are never challenged: its
credentials already name the caller.

## The authentication and factor enrollment policies

Two more policies set what a session has to prove and how a user enrolls an
authentication method. You add the files yourself; `zitadel project create`
writes neither. A sign-in evaluates the authentication policy. No enrollment
evaluates the factor enrollment policy yet, so its settings have no effect.
You can test the authentication policy, as
[Testing a policy](#testing-a-policy) shows.

`authentication.json` is the authentication policy:

``` json
{
  "$schema": "../meta/policy.json",
  "policy": "authentication",
  "config": { "mfa_enforced": true }
}
```

| Setting | What it does | Values |
| --- | --- | --- |
| `mfa_enforced` | A session has to prove at least two different factor types. | `true` or `false` |

With `"mfa_enforced": true` a sign-in completes only when its checks prove two
factor types: a password and a passkey, or a passkey that verified the user
with its PIN or biometric check. A password alone, a passkey without that
check, and an external sign-in alone do not complete. The login then stays on its step and shows that more verification is needed. A sign-in follows the policy of the
release it started under. A token refresh and a session read do not evaluate
the policy yet.

`factor_enrollment.json` is the factor enrollment policy:

``` json
{
  "$schema": "../meta/policy.json",
  "policy": "factor_enrollment",
  "config": { "first_enrollment": "none", "factor_enrollment_link_seconds": 86400 }
}
```

| Setting | What it does | Values |
| --- | --- | --- |
| `first_enrollment` | Whether a user needs an administrator to enroll the first method of a factor type. `none`: the user needs no administrator. | `none` |
| `factor_enrollment_link_seconds` | How many seconds an enrollment link is valid after an administrator issues it. | 1 to 2147483647 |

With `"mfa_enforced": true`, a release is refused unless all of these hold:

- `factor_enrollment.json` sets `first_enrollment`.
- Every user schema that enables `password`, `passkey` or `sso` in
  `x-auth-methods` also enables `passkey`. Only a passkey meets `mfa_enforced`
  so far.
- Every flow definition of a checked schema offers a passkey. Its `login`
  purpose, if it has one, reaches a step with a `kind: passkey` action. Its
  `register` purpose, if it has one, reaches a step with a
  `kind: passkey_register` action. When the flow definition has both purposes,
  a step that one purpose reaches only by changing to the other does not
  count. Under `login`, a step reached only through `user_already_exists` does
  not count either. A flow definition without one of the two purposes is still
  checked for it when a step routes `user_already_exists` (to sign-in), or
  `user_not_found` or `sso_user_not_found` (to sign-up). The check then starts
  at the step that the transition points to. A purpose that reaches only
  steps with `complete` is not checked.

The error shows the policy, the schema or the flow definition to change. For
a flow definition it lists the steps that count.

The default login flow has no passkey action, so it cannot be deployed with
`"mfa_enforced": true`. To fix it, edit the flow file in `.zitadel/flows/`. Add
a `passkey` action to a login step and a `passkey_register` action to a
register step, each with a transition of the same name. The section "Offer a
password or a passkey" in `.zitadel/flows/README.md` shows how. The
`passkey-first` preset's flow is a complete example.

`zitadel policy test` takes `authentication.test.json`. It takes no test file
for the factor enrollment policy yet.

## Publishing

Edit the file, then run `zitadel deploy --dry-run` to see the change and
`zitadel deploy` to publish it. A password set from then on is checked
against the policy of the deployed release. Sign-ins, sign-ups and API calls
from your app get the release that serves their origin, a preview URL
included. The console and callers with no origin, such as the CLI, get your
newest primary deployment's. Passwords already stored are not checked again.

Your editor validates the file against `.zitadel/meta/policy.json`, and
`zitadel deploy` refuses an unknown setting, a value outside its bounds or a
file not named after its policy before anything is sent.

A policy keeps its revisions. Deploying without the file switches the policy
off for sign-ins, sign-ups and the API alike, and deploying the file again
brings it back.

## Testing a policy

`password.test.json` beside the policy holds cases you write:
an input, and the decision you expect. `zitadel policy test` sends each case
to Zitadel, which evaluates it exactly as a real password set would, and
reports the ones that do not hold. Your editor validates the file against
`.zitadel/meta/policy-test.json`, and `zitadel deploy` never carries it.

``` json
{
  "$schema": "../meta/policy-test.json",
  "policy": "password",
  "cases": [
    {
      "name": "too short",
      "input": { "password": "short1" },
      "expect": { "allowed": false, "violations": ["min_length"] }
    },
    {
      "name": "15 characters, counted as written",
      "input": { "password": "Passwört-sicher" },
      "expect": { "allowed": true }
    }
  ]
}
```

- `input` is what the operation receives: the password itself, so the
  test also covers how it is counted (`Passwört-sicher` is 15 characters,
  though 16 bytes).
- `facts` is what a real password set would look up: `self_service`
  (default `true`, a user setting their own password) and `history_matches`
  (default `[]`, whether the password matches each of the user's kept ones,
  current first). With `history_depth` 2 or more, a case with
  `"facts": { "history_matches": [false, true] }` checks that reusing the
  previous password is refused.
- `expect` takes `allowed`, and optionally the `code` the operation answers
  with (such as `user.password_empty`) and exactly the `violations` it reports.
  The decision and the rules hold wherever a password is set; the `code` is
  what an API call answers, while your app's sign-up shows the same rules as
  errors on the password field.
- A test of the sign-up policy, `sign_up.test.json`, names the challenge
  each sign-up solved: `"input": { "solved_challenge": "zitadel_pow" }`.

A test of the authentication policy, `authentication.test.json`, has no
`input`. Each case names the `operation` (`auth.attempt.hand_off`,
`token.refresh` or `session.read`) and states the checks the user completed
in `facts.completed_factors`, in the form an attempt returns them:

``` json
{
  "$schema": "../meta/policy-test.json",
  "policy": "authentication",
  "cases": [
    {
      "name": "password only",
      "operation": "auth.attempt.hand_off",
      "facts": {
        "completed_factors": [
          { "method": "password", "verified_at": "2026-04-28T15:32:00Z" }
        ]
      },
      "expect": {
        "allowed": false,
        "code": "att.unmet_authentication_requirements",
        "violations": ["mfa"]
      }
    },
    {
      "name": "passkey with user verification",
      "operation": "auth.attempt.hand_off",
      "facts": {
        "completed_factors": [
          {
            "method": "passkey",
            "verified_at": "2026-04-28T15:32:00Z",
            "payload": {
              "method": "passkey",
              "credential_id": "Y3JlZGVudGlhbDE",
              "user_verified": true
            }
          }
        ]
      },
      "expect": { "allowed": true }
    }
  ]
}
```

- With `"mfa_enforced": true` the checks must prove two factor types. A
  password is one type and a passkey is the other. A passkey with
  `"user_verified": true` counts as both.
- The `identifier` and `sso` checks count as no factor type. A passkey that
  is enrolled during the sign-in is stated as a `passkey` check.
- A `passkey` check needs its `payload`. A `payload` names the same `method`
  as its check. Every check needs `verified_at`, which the rule does not
  read.
- A refusal has the violation `mfa`. For `auth.attempt.hand_off` it also has
  the `code` `att.unmet_authentication_requirements` when the checks hold a
  password, a passkey or an `sso` check.

`zitadel policy test --release <id>` runs the same cases against the policy a
release pins. Test the files before `zitadel preview` or `deploy`: a pull
request's `preview` applies its policy on that pull request's preview URLs, and
`deploy` on your app and for your backend. In CI, run the test in the
pull-request job before `preview`. Without a policy, the cases run against
none, which shows what would get through.
