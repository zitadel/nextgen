# Permission

`auth.can` answers a question about a caller with `true` or `false`, and `auth.canAll` is `true` only when the answer is `true` for every object. `auth.decide` and `auth.decideAll` return the whole answers. The default decider reads the roles of the token.

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import type { ZitadelPrincipal } from "@zitadel/auth/dialect";
import { ZitadelRole } from "@zitadel/auth/identifier";

declare const principal: ZitadelPrincipal;

const allowed = await auth.can(principal, ZitadelRole.from("admin"));
console.log(allowed);
```

## Ask a policy service

`ZitadelAuthZenDecider` asks a service that speaks the OpenID AuthZEN Authorization API. It answers only an action on an object, and every answer of the service must hold a `decision`.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelAuthZenDecider } from "@zitadel/auth/authzen";

const config = ZitadelAuthConfig.fromEnv(process.env);
const base = new ZitadelAuth(config);
const auth = new ZitadelAuth(config, {
  decider: new ZitadelAuthZenDecider(base, { endpoint: "https://policy.example.com" }),
});
```
