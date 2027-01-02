# Guards

A guard decides about one request: proceed, redirect, or refuse. `wrap` puts a guard before a handler. A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

Only a browser page load is redirected to the login page: a `GET` or `HEAD` that accepts `text/html` and carries no `Authorization` header. Every other request without a session gets 401 with a `WWW-Authenticate` challenge, from the login guard and from the role, scope, permission, step-up and actor guards. A wildcard `Accept: */*` is not a page load.

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { wrap } from "@zitadel/auth/guard";
import { ZitadelRole } from "@zitadel/auth/identifier";

const admin = wrap(
  auth.guards.role(ZitadelRole.from("admin")),
  async (_request, { principal }) => Response.json(principal),
);

export default admin;
```

| Guard | Proceeds when |
| --- | --- |
| `login()` | the request has a session |
| `reject(options)` | the request has a session or a token. It never redirects. With `proofs`, it also checks DPoP proofs |
| `role`, `scope`, `permission` | the caller holds the role, scope, or action |
| `stepUp` | the login is strong or recent enough |
| `actor()` | someone acts for the user |

A service token passes a guard only with `callers: ["service"]` and an expectation.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin, also for another subdomain of your site. It answers 403. A request with a token is not affected.

A guard always runs the guards inside it, also after a session middleware. Only `ZitadelAllGuards` hands the caller of one guard to the next, so that a proof is checked once.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `ZitadelAllGuards` and across stacked guards and middleware. The session middleware refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all.

## Ask for a stronger login

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;

export const pay = auth.guards.stepUp({ mfa: true, maxAgeSeconds: 300 });
// For an API, name its guard. The caller then gets a challenge instead of a login page.
export const payApi = auth.guards.stepUp({ mfa: true }, auth.guards.reject());
```

A page load is sent to a new login. An API answers 401 with `insufficient_user_authentication` (RFC 9470). A request that is not a page load answers 401 with a challenge, in place of a login redirect.

## Signed-out pages

`auth.guards.signedOut("/home")` passes a request without a session, and sends a signed-in user to the path that you give. It serves pages such as the login page of the [hosted login](web-components.md). In that mode `auth.guards.login({ signIn })` sends a page load without a session to the login page of your application.

A guard refuses an option that it would not read, such as `team` on a scope guard or `signIn` outside the hosted mode: it throws `ZitadelAuthError` with `config_invalid` and the name of the option in `field`.
