# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA with the option `dpop`. The token, introspection and revocation requests then carry proofs. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```kotlin
val signer = ZitadelPemSigner(pemPrivateKey, "ES256", null)
val auth =
    ZitadelAuth(
        ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().dpop(signer).build(),
    )
```

`ZitadelPemSigner` reads a PKCS#8 or PKCS#1 RSA private key, and it signs with RS256, PS256, ES256, ES384 or EdDSA. For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. When a server asks for a nonce, the request is sent once more.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache. `ZitadelDPoPChecker` takes the replay guard, the accepted algorithms (default RS256, PS256, ES256, ES384 and EdDSA), the window in seconds (default and maximum 300), a nonce sealer, whether a bearer token is allowed (`bearerAllowed`, which has no default), the clock and the limit of proofs per user (default 5000).

```kotlin
val dpop =
    ZitadelDPoPChecker(
        ZitadelReplayGuard(auth.services().cache),
        null,
        null,
        null,
        false,
        null,
        null,
    )
val resource =
    auth.resource(
        ZitadelResourceUrl.of("https://orders.example.com"),
        ZitadelProtectedResource.Options(null, null, null, null, null, null, listOf(dpop), false),
    )
```

The same checker works with an API guard of `auth.guards().reject(...)`, given in the `proofs` list of its options, and with an MCP endpoint. Check the proof of a request only one time. In a chain of guards, put one guard that checks proofs first. A second guard that checks proofs refuses the request, because the proof was used.

With `bearerAllowed` set to `false`, a token must come with a proof. Set it to `true` to accept tokens that are not bound. A bound token is still refused as `Bearer`.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `maxProofsPerUser` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account.

## Signed requests

The sender signs each request with `ZitadelHttpSignatureSender`. The API checks the signature with `ZitadelHttpSignatureChecker`, which takes the public keys of the callers, the clock, the largest age of a signature in seconds and a replay guard:

```kotlin
val checker =
    ZitadelHttpSignatureChecker(
        callerKeys,
        ZitadelClock.SYSTEM,
        300L,
        ZitadelReplayGuard(auth.services().cache),
    )
```

The checker needs at least one key. A token with a `cnf` claim is bound to a key. It passes only a checker whose `bindsKey()` is true, and only if the signing key has the thumbprint in `cnf.jkt`. If the API also has a DPoP checker, the DPoP checker alone compares `cnf.jkt`.

The signature covers the public address of the API and the digest of the body. The checker refuses a signature that was used before, as `proof_repeated`. A `null` replay guard turns that check off. Give several servers a replay guard over a shared cache.

Keep tokens on the server with [stored sessions](sessions.md), keep access tokens short-lived, and revoke tokens that leaked.
