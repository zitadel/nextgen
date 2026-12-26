# Web components

The Zitadel web components keep the session at ZITADEL. `ZitadelHostedSession` reads it on your server.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelSecret } from "@zitadel/auth/credential";
import { ZitadelProjectId } from "@zitadel/auth/identifier";
import { ZitadelHostedSession } from "@zitadel/auth/session";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env), {
  sessionSource: new ZitadelHostedSession({
    projectId: ZitadelProjectId.from(process.env.ZITADEL_PROJECT_ID ?? ""),
    projectSecret: ZitadelSecret.from(process.env.ZITADEL_PROJECT_SECRET ?? ""),
    fetch: globalThis.fetch,
  }),
});

export default auth.routes();
```

With this source, `auth.routes()` also forwards `/__nextgen` to ZITADEL, so that the components reach it from the address of your application.
