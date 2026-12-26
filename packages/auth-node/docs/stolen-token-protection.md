# Stolen token protection

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request with `ZitadelHttpSignatureSender` from `@zitadel/auth/proof`. The API checks the signature.

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import type { ZitadelPublicKey } from "@zitadel/auth/jose";
import { ZitadelHttpSignatureChecker } from "@zitadel/auth/proof";

declare const callerKeys: readonly ZitadelPublicKey[];

export const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  proofs: [new ZitadelHttpSignatureChecker(callerKeys)],
});
```
