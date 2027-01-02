# Stolen token protection

A bound token is worthless without its key. DPoP (RFC 9449) is the standard way, which a ZITADEL server and many clients understand. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key with `ZitadelAuthOptions.Dpop`. The token, introspection and revocation requests then carry proofs, and so does `ZitadelAuthorizedClient`. Keep the key as long as you keep the tokens. Servers that share a token cache need the same key.

```csharp
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv(), new() { Dpop = ZitadelFakes.Signer() });
var api = new HttpClient(new ZitadelAuthorizedClient(auth.Tokens.Service()));
```

`ZitadelFakes.Signer` makes a new key at each start: use your own `IZitadelSigner` in production. A DPoP key is ES256. For Ed25519 keys, add [EdDSA](../README.md#eddsa). For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. Introspection and revocation do not need the list. When a server asks for a nonce, the request is sent once more. A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```csharp
var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.Cache));
var api = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"), proofs: [checker]);
```

The same checker works with `Proofs` of a reject guard and of `ZitadelMcpEndpoint`. Check the proof of a request only one time.

By default a token must come with a proof. These arguments change the checker: `allowBearer` also accepts tokens that are not bound, `algorithms` sets the accepted algorithms, `window` sets how old a proof can be (at most 5 minutes), and `nonce` makes a client put a value of the server into its proof. `maxProofsPerUser` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `maxProofsPerUser` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `maxEntries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header.

## Signed requests

The sender signs each request with `ZitadelHttpSignatureSender`. The API checks the signature with `ZitadelHttpSignatureChecker(keys)`.

A token with a `cnf` claim is bound to a key. It passes only a checker that binds a key, and only if the signing key has the thumbprint in `cnf.jkt`. If the API also has a DPoP checker, the DPoP checker alone compares `cnf.jkt`.

The signature covers the digest of the body. `POST`, `PUT` and `PATCH` need it also with an empty body. The checker refuses a signature that was used before, and keeps them in the memory of one process. With several servers, pass a `ZitadelReplayGuard` with a shared cache.
