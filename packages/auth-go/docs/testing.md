# Testing

The package `testkit` has fakes. Import it in test files only.

```go
clock := testkit.NewFixedClock(time.Now())
issuer := testkit.NewFakeIssuer(t, clock)
a, err := auth.New(issuer.Config())
if err != nil {
	return err
}
token := issuer.Token(testkit.NewFakeUser("ada", testkit.WithRole("admin")), "https://api.example.com")
```

## Contract tests

Each interface has one contract test. Run it against your own implementation.

```go
testkit.TestCache(t, func(*testing.T) port.ZitadelCache { return port.NewMemoryCache(time.Now, 0) })
```

The package `mcpauth/testkit` has `TestRegistration` and `TestTokenStore`.
