# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one, which a Zitadel server and many clients understand. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA with the option `dpop`. The token, introspection and revocation requests then carry proofs, and so does `authorizedFetch`. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import type { ZitadelSigner } from "@zitadel/auth/jose";
import { authorizedFetch } from "@zitadel/auth/token";

declare const signer: ZitadelSigner;

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env), { dpop: signer });
export const api = authorizedFetch(auth.tokens.service());
```

For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. Introspection and revocation do not need the list. A `Bearer` answer is an error, so that a token is never used without its binding. When a server asks for a nonce, the request is sent once more. A request body that cannot be read again is not sent again.

A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelDPoPChecker, ZitadelReplayGuard } from "@zitadel/auth/proof";

declare const auth: ZitadelAuth;

const dpop = new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.cache));
export const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  proofs: [dpop],
});
```

The same checker works with `proofs` on a reject guard and on `ZitadelMcpEndpoint`.

Check the proof of a request only one time. In a `ZitadelAllGuards`, put one guard that checks proofs first. Add guards that read the caller, such as a role or a step-up guard, after it. A second guard that checks proofs refuses the request, because the proof was used.

By default a token must come with a proof. These options change the checker:

- `allowBearer: true` also accepts tokens that are not bound. A bound token is still refused as `Bearer`.
- `algorithms` sets the accepted algorithms.
- `windowSeconds` sets how old a proof can be. The default is 300.
- `nonce: sealer` makes a client put a value of the server into its proof.
- `maxProofsPerUser` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `maxProofsPerUser` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `maxEntries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header. The path is the path of the request that the guard sees. If a router removes a prefix before the guard, the address does not match, so put the guard in front of that router.

## Signed requests

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request with `ZitadelHttpSignatureSender` from `@zitadel/auth/proof`. The API checks the signature.

A token with a `cnf` claim is bound to a key. It passes only a checker with `bindsKey`, such as `ZitadelHttpSignatureChecker`, and only if the signing key has the thumbprint in `cnf.jkt`. If the API also has a DPoP checker, the DPoP checker alone compares `cnf.jkt`. Your own checker sets `bindsKey: true` only if it does this check.

The signature must cover the public address of the API. A guard of a resource does not read the `Host` header.

It also refuses a signature that covers one name twice, more than 32 names, or more than 64 KiB of signed data.

The checker refuses a signature that was used before. It keeps them in the memory of one process. With several servers, pass `replay: new ZitadelReplayGuard(auth.cache)` with a shared cache. `replay: false` turns the check off.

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
