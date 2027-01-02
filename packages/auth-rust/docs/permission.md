# Permissions

`auth.can(..)` answers one question with a `bool`. `auth.can_all(..)` is `true` only when every object is allowed, and also when there is no object. `auth.decide(..)` and `auth.decide_all(..)` return the `ZitadelAnswer`s with their reasons.

The default deciders read the roles and scopes of the caller. Give the builder a decider of your own with `.decider(..)` for other rules.

```rust,ignore
let guard = auth.guards().permission(ZitadelSubject::Role("admin".parse()?))?;
```

A role belongs to a team. A request without a team checks the team of the caller. A role that belongs to no team never passes, and an empty role or scope name is refused, even when the application decider would say yes.
