# Permission

```java
boolean admin = auth.can(principal, ZitadelRole.of("admin"));
ZitadelAnswer answer = auth.decide(principal, ZitadelAction.of("read"));
```

`auth.canAll` is `true` only when the answer is `true` for every object, and `auth.decideAll` returns the whole answers. Roles and scopes are read from the token. Actions need a decider: give your own `ZitadelDecider` in the `decider` option. Without one, an action is refused. Check yours with `ZitadelDeciderContract`.

