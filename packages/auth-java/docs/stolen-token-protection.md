# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA with the option `dpop`. The token, introspection and revocation requests then carry proofs. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```java
ZitadelAuth auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().dpop(signer).build());
```

For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. Introspection and revocation do not need the list. When a server asks for a nonce, the request is sent once more.

A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```java
var dpop = new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.services().cache()));
var options = new ZitadelProtectedResource.Options(null, null, null, null, null, null, List.of(dpop), false);
```

The same checker works with a reject guard and with `ZitadelMcpEndpoint`.

Check the proof of a request only one time. In a `ZitadelAllGuards`, put one guard that checks proofs first. A second guard that checks proofs refuses the request, because the proof was used.

By default a token must come with a proof. The long constructor of the checker takes these settings:

- `allowBearer` also accepts tokens that are not bound. A bound token is still refused as `Bearer`.
- `algorithms` sets the accepted algorithms.
- `windowSeconds` sets how old a proof can be. The default and the maximum are 300.
- `nonce` makes a client put a value of the server into its proof.
- `maxProofsPerUser` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `maxProofsPerUser` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `maxEntries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header.

## Signed requests

The sender signs each request with `ZitadelHttpSignatureSender`. The API checks the signature.

```java
var checker = new ZitadelHttpSignatureChecker(callerKeys);
```

A token with a `cnf` claim is bound to a key. It passes only a checker whose `bindsKey()` is true, and only if the signing key has the thumbprint in `cnf.jkt`. If the API also has a DPoP checker, the DPoP checker alone compares `cnf.jkt`.

The signature covers the public address of the API and the digest of the body. The checker refuses a signature that was used before. It keeps them in the memory of one process, so give several servers a replay guard of a shared cache.

## Also

Keep tokens on the server with [stored sessions](sessions.md), keep access tokens short-lived, and revoke tokens that leaked.
