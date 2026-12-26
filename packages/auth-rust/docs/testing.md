# Test your application

Feature `testkit` has a login server in memory. It is an HTTP client, so no network is used.

```rust,ignore
let clock = ZitadelFixedClock::at(1_800_000_000);
let issuer = ZitadelFakeIssuer::new(clock.clone());
issuer.sign_in(ZitadelFakeUser::new("ada").role("admin", "acme"));
let auth = ZitadelAuth::builder(config).http_client(issuer.clone()).clock(clock).build()?;
```

`issuer.authorize(login_page)` answers a login page with the query of the callback. `issuer.access_token(..)` makes a token for your API.

The tests of the library in `tests/it` also use the Zitadel mock server in a container, so Docker must run.
