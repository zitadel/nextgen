# Permission

`auth.can` answers a question about a caller with `true` or `false`, and `auth.canAll` is `true` only when the answer is `true` for every object. `auth.decide` and `auth.decideAll` return the whole answers. The default decider reads the roles and scopes of the token. Every failure means no.

```swift
let allowed = try await auth.can(principal, .role(ZitadelRole("admin")))
print(allowed)
```

## Ask a policy service

`ZitadelAuthZenDecider` asks a service that speaks the OpenID AuthZEN Authorization API. It answers only an action on an object.

```swift
let config = try ZitadelAuthConfig.fromEnv()
let decider = try ZitadelAuthZenDecider(
    ZitadelAuth(config), ZitadelAuthZenConfig(endpoint: "https://policy.example.com"))
let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(decider: decider))
```
