# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request.

### Send

Give the application a key for ES256 or EdDSA with the option `dpop`. The token, introspection and revocation requests then carry proofs. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to.

```swift
let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv(), options: ZitadelAuthOptions(dpop: signer))
```

A proof is never sent to another origin.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```swift
let dpop = try ZitadelDPoPChecker(replay: ZitadelReplayGuard(auth.cache))
let orders = try auth.resource(
    ZitadelResourceUrl("https://orders.example.com"),
    options: ZitadelProtectedResourceOptions(proofs: [dpop]))
```

The same checker works with `checkers` on a reject guard and with `proofs` on `ZitadelMcpEndpoint`. By default a token must come with a proof. `allowBearer: true` also accepts tokens that are not bound, `algorithms` sets the accepted algorithms, `windowSeconds` sets how old a proof can be (300 by default), and `nonce:` makes a client put a value of the server into its proof. `maxProofsPerUser` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `maxProofsPerUser` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `maxEntries` well above the limit.

## Signed requests

A signature on the request proves that the sender has a private key. The sender signs each request with `ZitadelHttpSignatureSender`. The API checks the signature with `ZitadelHttpSignatureChecker`.

```swift
let checker = try ZitadelHttpSignatureChecker(keys: [signer.publicKey()], replay: ZitadelReplayGuard(auth.cache))
let orders = try auth.resource(
    ZitadelResourceUrl("https://orders.example.com"),
    options: ZitadelProtectedResourceOptions(proofs: [checker]))
```

The signature covers the digest of the body, so check the signature before any code reads the body.
