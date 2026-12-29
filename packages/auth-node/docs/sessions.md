# Sessions

A session source keeps the session between requests. The default keeps it sealed in a cookie.

## Keep sessions on the server

Use a stored session when the cookie must stay small, or when logout must end the session at once.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelSealer } from "@zitadel/auth/credential";
import { ZitadelMemoryStore, ZitadelStoredSession } from "@zitadel/auth/session";

const config = ZitadelAuthConfig.fromEnv(process.env);
const auth = new ZitadelAuth(config, {
  sessionSource: new ZitadelStoredSession({
    store: new ZitadelMemoryStore(),
    sealer: new ZitadelSealer(config.secrets ?? []),
    lifetime: config.lifetime ?? { idleSeconds: 3600, maxSeconds: 86_400 },
  }),
});
```

`ZitadelMemoryStore` holds sessions of one process; it keeps at most 100 records per user and 100000 in total, removes expired records on create and refuses a create over the total limit. For more processes, write a store and test it with `sessionStoreContract`.

## Use the session of the web components

`ZitadelHostedSession` asks ZITADEL who the user is. See [web-components.md](web-components.md).

## Renewal

The library renews the access token before it expires. It renews once for parallel requests of one session. Use `auth.middleware()` to load and renew a session in your own handler.

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;

export default (request: Request) =>
  auth.middleware().handle(request, async (_request, { session }) => {
    return new Response(session?.userId ?? "nobody");
  });
```
