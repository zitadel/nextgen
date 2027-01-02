# Guards

A guard decides whether a request can continue. It is a `tower` layer.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

| Guard | Use |
| --- | --- |
| `auth.guards().login()` | a user with a session |
| `auth.guards().signed_out(path)` | a page for users without a session |
| `auth.guards().permission(subject)` | a role, a scope or an action |
| `auth.guards().step_up(assurance)` | a stronger or newer login (RFC 9470) |
| `auth.guards().reject()` | a session or a token, with 401 or 403 and no login page |
| `auth.guards().actor(allow)` | who can act for a user |

Your own guard implements `ZitadelGuard`. Test it with `testkit::test_guard`.

In an axum handler, take `ZitadelAxumPrincipal` or `ZitadelAxumUserSession` from the `axum` feature of `zitadel-auth` as an argument. A handler that takes them answers a request without a caller with 401, so put a guard in front of it.

The login guard sends a `GET` or `HEAD` request without a session to the login page, with status 302. Other methods get 401.

The role, scope, permission, step-up and actor guards send only a browser page load to the login page: a `GET` or `HEAD` request that accepts `text/html` and has no `Authorization` header. Every other request without a caller gets `401` with a `WWW-Authenticate` header, including a request with `Accept: */*`, a request without `Accept`, a request with a token and a `POST`. The login guard itself is unchanged.

The permission and step-up guards of `auth.guards()` find the session themselves. You do not add the login guard before them. The step-up guard sends a page load to a stronger login, and answers other requests with a challenge.

A guard refuses an option that it does not use, with `config_invalid`. `login_with(..)` needs the hosted login. `team(..)` on a scope needs `object(..)` first, because no team changes a scope of the caller. `callers` with services needs `tokens`, and `proofs` needs `tokens` and a checker.

`reject()` passes users with a session. To pass access tokens too, add `tokens(verifier, expectation)`. To pass services, call `callers` after it. A request without a session or a token gets 401. A caller of another kind gets 403. A token that is bound to a key (`cnf`) gets 401, because this guard does not prove the key. With `proofs(address, checkers)` after `tokens`, the guard checks DPoP proofs against the public address of the API.

A guard always runs the guards inside it, also after a session middleware. Only `ZitadelAllGuards` gives the caller of one guard to the next one, so that the library checks a proof once. `ZitadelRejectGuard::new(..)` with `tokens` and without `sessions` takes a token only. `auth.guards().reject()` also takes a session.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `ZitadelAllGuards` and across stacked guards and layers. The session middleware refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin. Another subdomain of your site is also another origin. The guard answers 403. This rule does not apply to a request with a token.

In the hosted login, `login()` sends a page load to your login page, and `signed_out(path)` keeps signed-in users away from it. A guard answers 503 when the server cannot be asked.

A decider that cannot answer means no, with status 403. An outage of the decider gives 503.
