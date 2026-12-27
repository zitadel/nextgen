# Stolen token protection

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request with `ZitadelHttpSignatureSender` from `@zitadel/auth/proof`. The API checks the signature.

A token with a `cnf` claim is bound to a key. It passes only a checker with `bindsKey`, such as `ZitadelHttpSignatureChecker`, and only if the signing key has the thumbprint in `cnf.jkt`. Your own checker sets `bindsKey: true` only if it does this check.

The checker refuses a signature that was used before. It keeps them in the memory of one process. With several servers, pass `replay: new ZitadelReplayGuard(auth.services.cache)` with a shared cache. `replay: false` turns the check off.

The signature covers the digest of the body. `POST`, `PUT` and `PATCH` need it also with an empty body, so a signed body cannot be removed. The checker refuses a multipart body and a request whose body was read before, so check the signature before any code reads the body.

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
