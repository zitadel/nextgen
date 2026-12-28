# Guards

A guard answers with proceed, redirect or refuse. `auth.Guards` has `Login`, `SignedOut`, `Reject`, `Role`, `Scope`, `Permission`, `StepUp` and `Actor`.

```csharp
app.MapGet("/admin", () => "ok")
    .RequireZitadel(auth.Guards.Role(ZitadelRole.From("admin")));
```

A role or scope guard with `Callers`, `Expectation` or `Proofs` in its `ZitadelRejectOptions` is an API guard, which refuses and never redirects. Without one of them it is a web guard.

A write with a session cookie from another origin gets 403. A refusal has an empty body unless `ProblemDetails` is set. A temporary error gets 503 with `Retry-After: 5`.
