# Guards

A guard decides whether one request can pass.

```go
admins, err := a.Guards().Role("admin")
if err != nil {
	return err
}
strong, err := a.Guards().StepUp(authorize.ZitadelAssurance{MFA: true})
if err != nil {
	return err
}
both, err := guard.All(admins, strong)
if err != nil {
	return err
}
mux.Handle("/payments", guard.Middleware(both)(handler))
```

`Permission` asks for a role, a scope or an action, also on one object: `a.Guards().Permission(permission.Scope("orders:write"))`. An action or an object needs a decider (`auth.WithDecider`). `Login` sends a browser to the login page. `Reject` answers 401 or 403. With `guard.WithProofs` and the public address of the API, it also checks DPoP proofs. `StepUp` asks for a stronger or newer login (RFC 9470). Implement `guard.ZitadelGuard` for your own rule. `Actor` refuses a user that another person acts for, for example a support agent: `a.Guards().Actor(nil)`. Give it a function to allow some of them.

In the hosted login, `Login` sends a page load to your login page, and `SignedOut` keeps signed-in users away from it. A guard answers 503 when the server cannot be asked.
