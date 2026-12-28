# Protect against stolen tokens

A bearer token works for whoever holds it. A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one, which a ZITADEL server and many clients understand. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA. The token, introspection and revocation requests then carry proofs, and so do the clients of `auth.service_tokens(..)`. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```rust,ignore
let auth = ZitadelAuth::builder(config).dpop(signer).build()?;
let source = auth.service_tokens(scopes, resources);
let client = ZitadelAuthorizedClient::new(http, source, &api)?;
```

For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. A `Bearer` answer is an error, so that a token is never used without its binding. Introspection and revocation do not need the list. When a server asks for a nonce, the request is sent one more time.

A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```rust,ignore
let clock = Arc::new(ZitadelSystemClock);
let dpop = ZitadelDPoPChecker::new(ZitadelReplayGuard::new(cache), clock);
let api = auth.resource(address).proof(dpop);
```

The same checker works with `proofs(address, checkers)` on a reject guard, and with `proof(checker)` on an MCP endpoint.

Check the proof of a request only one time. In `ZitadelAllGuards`, put one guard that checks proofs first. Add guards that read the caller, such as a role or a step-up guard, after it. A second guard that checks proofs refuses the request, because the proof was used.

By default a token must come with a proof. These methods change the checker:

- `allow_bearer()` also accepts tokens that are not bound. A bound token is still refused as `Bearer`.
- `algorithms(..)` sets the accepted algorithms.
- `window(..)` sets how old a proof can be. The default is 5 minutes.
- `nonce(sealer)` makes a client put a value of the server into its proof.
- `max_proofs_per_user(..)` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold as many of them as `max_proofs_per_user` sets. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `max_entries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header. The path is the path of the request that the guard sees. If a router removes a prefix before the guard (for example `Router::nest` in Axum), the address does not match. Put the guard in front of that router.

## Signed requests

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

`ZitadelHttpSignatureSender` signs a request. `ZitadelHttpSignatureChecker` checks it. Add the checker to an API with `.proof(checker)` or to the MCP endpoint with `.proof(checker)`.

`ZitadelHttpSignatureChecker` refuses a signature that covers one name twice, more than 32 names, or more than 64 KiB of signed data. For a protected resource or the MCP endpoint, the signed authority is the one of the public address of the API.

`ZitadelHttpSignatureChecker` refuses a signature that was used before. It keeps the used signatures in the memory of the process. With several servers, give it a shared cache with `replay_guard(..)`.

A token with a `cnf` claim is bound to a key. It passes only a check that proves this key. The signature checker needs `cnf.jkt`, and the request must be signed with the key of that thumbprint. It does not do this when the API also has a DPoP checker. It does not read other members of `cnf`. `ZitadelProtectedResource::check` sees no request, so it refuses every bound token. Your own `ZitadelProofChecker` returns true from `binds_key` only when `check` proves the key.
