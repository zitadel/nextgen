# Guards

```swift
let guards = auth.guards
let page = try guards.login()
let admin = try guards.all([page, guards.role(ZitadelRole("admin")), guards.stepUp(ZitadelAssurance(mfa: true, maxAgeSeconds: 300))])
```

| Guard | Passes |
| --- | --- |
| `login()` | a signed-in user; else redirects to the login |
| `signedOut()` | a visitor without a session |
| `reject()` | a caller with a valid bearer token |
| `role`, `scope`, `permission` | a caller that may do it |
| `stepUp` | a login that is strong and fresh enough |
| `actor` | an allowed impersonator, or none |
| `all` | every guard of the list |

An option that a guard does not use is `config_invalid`. A write with a session cookie from another origin is refused with 403.
