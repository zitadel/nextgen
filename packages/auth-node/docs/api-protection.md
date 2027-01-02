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

`orders.document.toResponse()` serves the protected resource metadata (RFC 9728).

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
  auth,
);

export default async (request: Request) => {
  const body = new TextDecoder().decode(await verifier.verify(request));
  return Response.json(JSON.parse(body));
};
```

`verify` checks the signature and the age. It refuses a second delivery of the same call with a guard in the memory of the process. With several servers, pass `replay: new ZitadelReplayGuard(auth.cache)` from `@zitadel/auth/proof` with a shared cache. `replay: false` turns the check off. With a `decrypter`, a body that is not encrypted is refused.

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. They are used for at most 24 hours after the last successful fetch, so an outage of more than 24 hours refuses all tokens with `server_unavailable`.
