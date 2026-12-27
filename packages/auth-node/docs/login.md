# Login

`auth.routes()` serves `/auth/login`, `/auth/callback` and `/auth/logout`. The login is the authorization code flow with PKCE. The library also checks the issuer of the answer (RFC 9207).

`/auth/login?return_to=/orders&team=acme` returns to `/orders` and asks for the team `acme`. The library refuses an answer for another team. `return_to` must be a path of the application. `?resource=https://api.example.com` asks for a token of that API (RFC 8707).

## Run own rules after a login

```ts
import { ZitadelAuth, ZitadelAuthConfig, ZitadelAuthError } from "@zitadel/auth";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env), {
  loginHooks: [
    {
      async afterLogin(session) {
        if (session.userId.startsWith("blocked-")) {
          throw new ZitadelAuthError("login_refused", {});
        }
        return session;
      },
    },
  ],
});
```

## Log in from a command-line tool

The tool opens the browser and waits for the answer on a local port (RFC 8252). It fails with `try_again` after five minutes.

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelLoopbackLogin } from "@zitadel/auth/node";

const tokens = await new ZitadelLoopbackLogin(auth.login).login({
  open: (address) => console.log(`Open ${address}`),
});
console.log(tokens.expiresAt);
```
