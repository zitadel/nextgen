# Permissions

`auth.can(..)` answers one question. `auth.can_all(..)` answers several questions in one call.

The default deciders read the roles and scopes of the caller. `ZitadelAuthZenDecider` asks a policy server with the AuthZEN API.

```rust,ignore
let guard = auth.guards().permission(ZitadelSubject::Role("admin".parse()?))?;
```

A role belongs to a team. A request without a team checks the team of the caller.
