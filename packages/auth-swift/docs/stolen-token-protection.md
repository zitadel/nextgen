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

The same checker works with `checkers` on a reject guard and with `proofs` on `ZitadelMcpEndpoint`. By default a token must come with a proof. `allowBearer: true` also accepts tokens that are not bound, `algorithms` sets the accepted algorithms, `windowSeconds` sets how old a proof can be (300 by default), and `nonce:` makes a client put a value of the server into its proof.

## Signed requests

A signature on the request proves that the sender has a private key. The sender signs each request with `ZitadelHttpSignatureSender`. The API checks the signature with `ZitadelHttpSignatureChecker`.

```swift
let checker = try ZitadelHttpSignatureChecker(keys: [signer.publicKey()], replay: ZitadelReplayGuard(auth.cache))
let orders = try auth.resource(
    ZitadelResourceUrl("https://orders.example.com"),
    options: ZitadelProtectedResourceOptions(proofs: [checker]))
```

The signature covers the digest of the body, so check the signature before any code reads the body.
