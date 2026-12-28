# Protection of stolen tokens

A bearer token works for whoever holds it. A proof binds it to a key.

## DPoP

Give a signer as the `dpop` option and the token requests carry DPoP proofs. An API checks them:

```java
var replay = new ZitadelReplayGuard(new ZitadelMemoryCache());
var options = new ZitadelProtectedResource.Options(null, null, null, null, null, null,
        List.of(new ZitadelDPoPChecker(replay)), false);
```

Several processes need a shared cache for the replay guard.

## HTTP message signatures

`ZitadelHttpSignatureSender` signs a request and `ZitadelHttpSignatureChecker` checks it against the public keys of the callers.

## Also

Keep tokens on the server with [stored sessions](sessions.md), keep access tokens short-lived, and revoke tokens that leaked.
