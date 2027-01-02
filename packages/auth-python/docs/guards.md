# Guards

A guard decides whether one request can pass.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

```python
admins = auth.guards.role(ZitadelRole("admin"))
strong = auth.guards.step_up(ZitadelAssurance(True, None, None), admins)
allowed = require(strong)
```

`ZitadelAllGuards(first, second)` needs both. `permission` asks for an action, also on one object; an action needs a decider (`ZitadelAuthOptions(decider=...)`). `login` sends a browser to the login page. `reject` answers 401 or 403. With `proofs` and the public address of the API, it also checks DPoP proofs. `step_up` asks for a stronger or newer login (RFC 9470). Implement `ZitadelGuard` for your own rule. `actor` refuses a user that another person acts for, for example a support agent. `allowed` lets some of them pass.

A guard always runs the guards inside it, also after a session middleware. Only `ZitadelAllGuards` hands the caller of one guard to the next, so that a proof is checked once. A guard of `reject` takes a token only.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `ZitadelAllGuards` and across stacked guards and middleware. The session middleware refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin, also for another subdomain of your site. It answers 403. A request with a token is not affected.

Only a browser page load is redirected to the login page: a `GET` or `HEAD` that accepts `text/html` and carries no `Authorization` header. Every other request without a session gets 401 with a `WWW-Authenticate` challenge, from the login guard and from the role, scope, permission, step-up and actor guards. A wildcard `Accept: */*` is not a page load.

In the hosted login, `login` sends a page load to your login page, and `signed_out` keeps signed-in users away from it. A guard answers 503 when the server cannot be asked.
