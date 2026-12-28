# Permission

```java
boolean admin = auth.can(principal, ZitadelRole.of("admin"));
ZitadelAnswer answer = auth.decide(principal, ZitadelAction.of("read"));
```

Roles and scopes are read from the token. Actions need a decider: give a `ZitadelDecider` in the `decider` option, such as `ZitadelAuthZenDecider` for an AuthZEN decision point (for example OpenFGA). Without one, an action is refused. Check yours with `ZitadelDeciderContract`.
