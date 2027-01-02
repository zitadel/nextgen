# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one, which a Zitadel server and many clients understand. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA. The token, introspection and revocation requests then carry proofs, and so do the clients of `token.Client`. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```go
a, err := auth.New(cfg, auth.WithDPoP(signer))
if err != nil {
	return err
}
source, err := a.Tokens().Service(job)
if err != nil {
	return err
}
client := token.Client(source)
```

For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. A `Bearer` answer is an error, so that a token is never used without its binding. Introspection and revocation do not need the list. When a server asks for a nonce, the request is sent once more. A request body that cannot be read again is not sent again.

A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```go
dpop, err := proof.NewDPoPChecker(proof.NewReplayGuard(a.Cache()), time.Now)
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(dpop))
```

The same checker works with `guard.WithProofs` on a reject guard, and with `policy.WithProofs` on an MCP server.

Check the proof of a request only one time. In `guard.All`, put one guard that checks proofs first. Add guards that read the caller, such as a role or a step-up guard, after it. A second guard that checks proofs refuses the request, because the proof was used.

By default a token must come with a proof. These options change the checker:

- `proof.WithAllowBearer()` also accepts tokens that are not bound. A bound token is still refused as `Bearer`.
- `proof.WithDPoPAlgorithms(...)` sets the accepted algorithms.
- `proof.WithWindow(...)` sets how old a proof can be. The default is 5 minutes.
- `proof.WithNonce(sealer)` makes a client put a value of the server into its proof.
- `proof.WithMaxProofsPerUser(...)` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold as many of them as `proof.WithMaxProofsPerUser` sets. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `maxEntries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header. The path is the path of the request that the guard sees. If a router removes a prefix before the guard, the address does not match, so put the guard in front of that router.

## Signed requests

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request.

```go
sender, err := proof.NewHTTPSignatureSender(signer)
if err != nil {
	return err
}
client := token.Client(source, token.WithProof(sender))
```

The API checks the signature.

```go
checker, err := proof.NewHTTPSignatureChecker(senderKeys, time.Now)
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(checker))
```

The checker refuses a signature that was used before. It keeps used signatures in memory. If you run several servers, give them one shared cache with `proof.WithReplayGuard(proof.NewReplayGuard(cache))`.

A token with a `cnf` claim names the key of its owner. The API accepts such a token only with a checker that compares that key. The signature checker compares the `jkt` value, but only when the API has no DPoP checker. A checker of your own does this when it implements `proof.ZitadelBindingChecker`.

The signature covers a digest of the body. A `POST`, `PUT` or `PATCH` request has one also when the body is empty. The checker refuses a multipart body. It also refuses a signature that covers one name twice, more than 32 names, or more than 64 KiB of signed data. With `guard.WithProofs` or a resource, the signed authority is the one of the public address of the API.
