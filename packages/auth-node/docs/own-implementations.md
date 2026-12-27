# Own implementations

Each port has a contract of cases in `@zitadel/auth/testkit`. A case has a `name` and a `run` that rejects when a rule is broken.

```ts
import type { ZitadelCache } from "@zitadel/auth/port";
import { cacheContract } from "@zitadel/auth/testkit";
import { it } from "vitest";

declare const createCache: () => ZitadelCache;

for (const { name, run } of cacheContract(createCache)) {
  it(name, run);
}
```

| Port | Contract |
| --- | --- |
| Cache, locker, clock | `cacheContract`, `lockerContract`, `clockContract` |
| Sessions | `sessionSourceContract`, `sessionStoreContract`, `sessionIndexContract` |
| Tokens | `tokenSourceContract`, `tokenVerifierContract`, `grantContract` |
| Keys | `signerContract`, `decrypterContract`, `algorithmContract` |
| Calls | `credentialContract`, `proofSenderContract`, `proofCheckerContract` |
| Login and logout | `authorizeStepContract`, `loginHookContract`, `logoutReceiverContract` |
| Access | `deciderContract`, `guardContract`, `dialectContract` |

`@zitadel/auth/client/testkit` has `tokenStoreContract` and `registrationContract`.

Pass your part to the `ZitadelAuth` options, for example `cache`, `locker`, `fetch`, `decider`, `dialect`, or `credential`.
