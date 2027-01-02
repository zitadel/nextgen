# Permission

`auth.can` answers a question about a caller with `true` or `false`, and `auth.canAll` is `true` only when the answer is `true` for every object. `auth.decide` and `auth.decideAll` return the whole answers. The default decider reads the roles and scopes of the token. Every failure means no.

```swift
let allowed = try await auth.can(principal, .role(ZitadelRole("admin")))
print(allowed)
```
