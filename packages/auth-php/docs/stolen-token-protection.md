# Stolen token protection

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request. With the `proofSender` option, every client that you build from a token source of `ZitadelAuth` signs its calls.

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

function signedClient(
    ZitadelAuthConfig $config,
    ZitadelHttp $http,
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
