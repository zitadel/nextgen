# Testing

`ZitadelFakeIssuer` of `ZitadelAuthTestKit` is a login server inside the test process. It signs real tokens.

```swift
import ZitadelAuth
import ZitadelAuthTestKit

let issuer = ZitadelFakeIssuer()
let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
let token = try await issuer.token()
```

`issuer.logIn(user)` sets the user of the next login. `issuer.requests` lists the calls. `issuer.answer(path)` replaces an answer. `ZitadelFixedClock` and `ZitadelFixedRandom` fix time and random values, `ZitadelScriptedTransport` fails on request and `ZitadelFakeUser` makes callers. The `zitadel*Contract` functions check your own implementations.

## The tests of this package

`swift test` runs the unit tests. `make spec` needs Docker: it starts the mock OAuth 2 server and runs the end-to-end specs in `spec/`.
