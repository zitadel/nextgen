# API protection

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { wrap } from "@zitadel/auth/guard";
import { ZitadelResourceUrl, ZitadelScope } from "@zitadel/auth/identifier";

const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  scopes: [ZitadelScope.from("orders:read")],
  callers: ["user", "service"],
  problemDetails: true,
});

export default wrap(orders.guard(), async (_request, { principal }) => Response.json(principal));
```

A JWT token is checked with the keys of the issuer. An opaque token is checked at the server (introspection).

`orders.document().toResponse()` serves the protected resource metadata (RFC 9728).

## Require signed requests

To accept only tokens that a stolen copy cannot use, add a checker with `proofs`. See [stolen token protection](./stolen-token-protection.md).

## Check webhooks of ZITADEL Actions

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelSecret } from "@zitadel/auth/credential";
import { ZitadelWebhookVerifier } from "@zitadel/auth/webhook";

const verifier = new ZitadelWebhookVerifier(
  ZitadelSecret.from(process.env.ZITADEL_SIGNING_KEY ?? ""),
  auth.services,
);

export default async (request: Request) => {
  const body = new TextDecoder().decode(await verifier.verify(request));
  return Response.json(JSON.parse(body));
};
```

`verify` checks the signature and the age. To refuse a second delivery of the same call, pass `replay: new ZitadelReplayGuard(auth.services.cache)` from `@zitadel/auth/proof`. With a `decrypter`, a body that is not encrypted is refused.
