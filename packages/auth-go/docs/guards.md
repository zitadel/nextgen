# Guards

A guard decides whether one request can pass.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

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

A guard refuses an option that it does not use with `config_invalid`. In the hosted mode, `LoginWithSignIn` gives one login guard its own sign-in options. `Permission` asks for a role, a scope or an action, also on one object: `a.Guards().Permission(permission.Scope("orders:write"))`. An action needs a decider (`auth.WithDecider`), and only an action can have an object. A decider with a method `Answers() []string` that names `role` or `scope` replaces the check of the token for that kind. `Login` sends a browser to the login page. `Reject` answers 401 or 403. With `guard.WithProofs` and the public address of the API, it also checks DPoP proofs. `StepUp` asks for a stronger or newer login (RFC 9470). Implement `guard.ZitadelGuard` for your own rule. `Actor` refuses a user that another person acts for, for example a support agent: `a.Guards().Actor(nil)`. Give it a function to allow some of them.

These guards are for browser pages. A browser page load without a session (no `Authorization` header, and `Accept` includes `text/html`) is sent to the login page. Any other request without a session, such as one with a bearer token or from an API client, gets 401 with a `WWW-Authenticate` challenge, so an API must use the API form in `api-protection.md`, with the guard of `a.Resource`, which answers 401 and 403.

A guard always runs the guards inside it, also after a session middleware. Only `guard.All` hands the caller of one guard to the next, so that a proof is checked once. A guard of `guard.NewReject` takes a token only, and `Reject` also takes a session.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `guard.All` and across stacked guards and middleware. The session middleware refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin, also for another subdomain of your site. It answers 403. A request with a token is not affected.

In the hosted login, `Login` sends a page load to your login page, and `SignedOut` keeps signed-in users away from it. A guard answers 503 when the server cannot be asked.
