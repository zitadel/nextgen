# Permissions

`auth.can(..)` answers one question with a `bool`. `auth.can_all(..)` is `true` only when every object is allowed, and also when there is no object. `auth.decide(..)` and `auth.decide_all(..)` return the `ZitadelAnswer`s with their reasons.

The default deciders read the roles and scopes of the caller. `ZitadelAuthZenDecider` asks a policy server with the AuthZEN API.

```rust,ignore
let guard = auth.guards().permission(ZitadelSubject::Role("admin".parse()?))?;
```

A role belongs to a team. A request without a team checks the team of the caller.
