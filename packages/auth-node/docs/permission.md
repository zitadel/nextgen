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

## Your own decider

To answer questions that the token cannot answer, implement `ZitadelDecider` and pass it as the `decider` option of `ZitadelAuth`. A question about an object needs a decider, and a question that no decider answers is refused.
