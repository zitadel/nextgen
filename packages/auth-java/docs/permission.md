# Permission

```java
boolean admin = auth.can(principal, ZitadelRole.of("admin"));
ZitadelAnswer answer = auth.decide(principal, ZitadelAction.of("read"));
```

`auth.canAll` is `true` only when the answer is `true` for every object, and `auth.decideAll` returns the whole answers. Roles and scopes are read from the token. Actions need a decider: give a `ZitadelDecider` in the `decider` option, such as `ZitadelAuthZenDecider` for an AuthZEN decision point (for example OpenFGA). Without one, an action is refused. Check yours with `ZitadelDeciderContract`.

## Ask a policy service

`ZitadelAuthZenDecider` asks a service that speaks the OpenID AuthZEN Authorization API. It answers only an action on an object, and every answer of the service must hold a `decision`.

```java
ZitadelAuth base = new ZitadelAuth(config);
var source = new ZitadelAuthZenDecider.Source(config.issuer().value(), base.services().http(),
        base.services().timeout(), base.serviceTokenSource());
var decider = new ZitadelAuthZenDecider(source,
        new ZitadelAuthZenDecider.Options("https://policy.example.com", null, null, null, null));
ZitadelAuth auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().decider(decider).build());
```
