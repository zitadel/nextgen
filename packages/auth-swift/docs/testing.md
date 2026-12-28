# Testing

`ZitadelFakeIssuer` in `ZitadelAuthTestKit` is a login server in memory: pass it as `services.http`. `ZitadelFixedClock` and `ZitadelFixedRandom` fix time and random values, `ZitadelScriptedTransport` fails on request and `ZitadelFakeUser` makes callers. The `zitadel*Contract` functions check your own implementations.
