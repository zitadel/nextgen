# Stolen token protection

A token is bound when only the holder of a private key can use it. The library has two ways to do that. DPoP (RFC 9449) is the standard one, which a Zitadel server and many clients understand. Signed requests (RFC 9421) also cover the body.

## DPoP

A proof is a small signed token in the `DPoP` header. It names the method and the address of one request. The token goes with the scheme `DPoP` in place of `Bearer`.

### Send

Give the application a key for ES256 or EdDSA in the `dpop` option. The token, introspection and revocation requests then carry proofs, and so do the calls of `ZitadelAuthorizedClient` with a token source of this `ZitadelAuth`. Keep the key as long as you keep the tokens, because a token only works with the key that it was bound to. Servers that share a token cache need the same key.

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

function boundClient(
    ZitadelAuthConfig $config,
    ZitadelHttpClient $http,
    ZitadelCacheInterface $cache,
    ClientInterface $inner,
): ZitadelAuthorizedClient {
    $key = ZitadelPemSigner::fromFile('dpop.pem', 'ES256', new ZitadelKeyId('dpop-1'));
    $auth = new ZitadelAuth($config, $http, $cache, new ZitadelAuthOptions(dpop: $key));

    return new ZitadelAuthorizedClient($inner, $auth->serviceTokens(), ['https://api.example.com']);
}
```

For token requests, the server must list the algorithm in `dpop_signing_alg_values_supported`, and it must answer with `token_type` `DPoP`. Introspection and revocation do not need the list. A `Bearer` answer is an error, so that a token is never used without its binding. When a server asks for a nonce, the request is sent once more. A request body that cannot be read again is not sent again. The `dpop` option cannot be set together with `proofSender`.

A session of the hosted login and the MCP client do not send proofs.

### Check

The checker needs a replay guard, which refuses a proof that was used before. If you run several servers, give them one shared cache.

```php
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\ZitadelAuth;

function boundApi(ZitadelAuth $auth, ClockInterface $clock, ZitadelCacheInterface $cache): ZitadelProtectedResource
{
    $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($cache), $clock);

    return $auth->resource(new ZitadelResourceUrl('https://api.example.com'), proofs: [$checker]);
}
```

The same checker works with `$auth->guards->reject(address: ..., proofs: ...)`, and with the `proofs` of a `ZitadelMcpEndpoint`.

Check the proof of a request only one time. In `all()`, put one guard that checks proofs first. Add guards that read the caller, such as a role or a step-up guard, after it. A second guard that checks proofs refuses the request, because the proof was used.

By default a token must come with a proof. These arguments change the checker:

- `allowBearer: true` also accepts tokens that are not bound. A bound token is still refused as `Bearer`.
- `algorithms` sets the accepted algorithms.
- `window` sets how old a proof can be. The default and the largest value is 5 minutes.
- `nonce` takes a `ZitadelSealer` and makes a client put a value of the server into its proof.
- `maxProofsPerUser` sets how many unexpired proofs one user and client can hold. The default is 5000. It is a whole number of at least 1.

### Limit for each user

The API remembers each proof until it is too old to be used again. One user and client of one issuer, by the `iss`, `sub` and `client_id` of the token, can hold `maxProofsPerUser` of them. A token without `sub` counts against its key. Only a proof that passes every other check counts.

A new proof over the limit gets status 429 with the error `proof_limit_reached`. Other users are not affected, and a used proof is still refused as `proof_repeated`. The API never forgets a proof early to make room. Room is free again when a proof expires.

A proof stays for about five minutes with the default window, so 5000 allows about 16 requests each second for one user and client. Raise the limit for a busy service account. The cache in memory holds 100,000 entries for all users, so keep its `maxEntries` well above the limit.

The API compares the address in the proof with the public address that you gave to the library. It does not read the `Host` header. The path is the path of the request that the guard sees. If a router removes a prefix before the guard, the address does not match, so put the guard in front of that router.

## Signed requests

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request. With the `proofSender` option, every client that you build from a token source of `ZitadelAuth` signs its calls.

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

function signedClient(
    ZitadelAuthConfig $config,
    ZitadelHttpClient $http,
    ZitadelCacheInterface $cache,
    ClientInterface $inner,
): ZitadelAuthorizedClient {
    $signer = ZitadelPemSigner::fromFile('sender.pem', 'ES256', new ZitadelKeyId('sender-1'));
    $sender = new ZitadelHttpSignatureSender($signer, tag: 'shop');
    $auth = new ZitadelAuth($config, $http, $cache, new ZitadelAuthOptions(proofSender: $sender));

    return new ZitadelAuthorizedClient($inner, $auth->serviceTokens(), ['https://api.example.com']);
}
```

The sender adds a random `nonce` to each signature, so two equal requests have different signatures.

The API checks the signature. The replay guard accepts each signature one time.

```php
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\ZitadelAuth;

/** @param list<ZitadelPublicKey> $senderKeys */
function signedApi(
    ZitadelAuth $auth,
    array $senderKeys,
    ClockInterface $clock,
    ZitadelCacheInterface $cache,
): ZitadelProtectedResource {
    $checker = new ZitadelHttpSignatureChecker($senderKeys, $clock, replayGuard: new ZitadelReplayGuard($cache));

    return $auth->resource(new ZitadelResourceUrl('https://api.example.com'), proofs: [$checker]);
}
```

A token with a `cnf` claim names the key of its owner. The signature checker compares the `jkt` value of the claim, but only when the API has no DPoP checker.

The checker refuses a signature that covers one name twice, more than 32 names, or more than 64 KiB of signed data. With a guard or a resource, the signed authority is the one of the public address of the API, without a default port. An own checker sees that address in the `Host` header.
