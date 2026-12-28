# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA. The token, introspection and revocation requests then carry proofs. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```python
auth = ZitadelAuth(config, ZitadelAuthOptions(dpop=signer))
```

For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. Introspection and revocation do not need the list. A `Bearer` answer is an error, so that a token is never used without its binding. When a server asks for a nonce, the request is sent once more.

A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```python
dpop = ZitadelDPoPChecker(ZitadelReplayGuard(auth.cache))
api = auth.resource("https://api.example.com", proofs=[dpop])
```

The same checker works on a `reject` guard and in `ZitadelMcpEndpointOptions(proofs=[dpop])`.

Check the proof of a request only one time. Put one guard that checks proofs first in `ZitadelAllGuards`.

By default a token must come with a proof. `allow_bearer=True` also accepts tokens that are not bound; a bound token is still refused as `Bearer`. `algorithms` and `window_seconds` (default 5 minutes) narrow the proofs, and `nonce=sealer` makes a client put a value of the server into its proof. `max_proofs_per_user` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `max_proofs_per_user` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `max_entries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header.

## Signed requests

A signature on the request proves that the sender has a private key (RFC 9421).

```python
sender = ZitadelHttpSignatureSender(signer)
signed = sender.prove(request, token, None)

checker = ZitadelHttpSignatureChecker(sender_keys)
api = auth.resource("https://api.example.com", proofs=[checker])
```

The checker refuses a signature that was used before. It keeps used signatures in memory; share a cache through its replay guard when you run several servers.

A token with a `cnf` claim names the key of its owner. The API accepts such a token only with a checker that compares that key.

The signature covers a digest of the body. The checker refuses a multipart body, a signature that covers one name twice, more than 32 names, or more than 64 KiB of signed data.
