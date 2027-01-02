# Testing

`com.zitadel.auth.testkit` has fakes that need no server.

```java
ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", clock);
String token = issuer.token(new ZitadelFakeUser("ada", "acme", List.of("admin"), List.of(), true), audience);
```

The issuer is also a `ZitadelHttpClient`: give it as the `http` option. `ZitadelScriptedTransport` answers with what you queue.

## The tests of this package

- `mvn -B verify` runs the unit tests.
- `make spec` runs the end-to-end specs in `spec/` against the mock server. It needs Docker.
