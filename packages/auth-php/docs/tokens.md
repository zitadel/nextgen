# Tokens

Token values print as `[redacted]`. Only `reveal()` gives the text.

## A job without a user

`serviceTokens()` uses the client credentials grant. The token is reused until 30 seconds before it expires. With `secrets` in the configuration it is kept sealed in the cache, so all processes share it.

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;

function reportingClient(ZitadelAuth $auth, ClientInterface $inner): ClientInterface
{
    $source = $auth->serviceTokens([new ZitadelScope('reports:read')], new ZitadelResourceUrl('https://api.example.com'));

    // The token goes only to these origins. The inner client must not follow redirects.
    return new ZitadelAuthorizedClient($inner, $source, ['https://api.example.com']);
}
```

For another client than the application, pass its credential:

```php
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;
use Zitadel\Auth\ZitadelAuth;

function otherClient(ZitadelAuth $auth, ZitadelSecret $secret): ZitadelTokenSourceInterface
{
    return $auth->tokens->service(new ZitadelSecretCredential(new ZitadelClientId('batch'), $secret));
}
```

Without a credential, `$auth->tokens->service()` gets the tokens of the application. The tokens of another credential are not cached. `$auth->tokens` needs web login, but `serviceTokens()` does not.

## A service account key file (RFC 7523)

```php
use Zitadel\Auth\Jose\ZitadelKeyFileSigner;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;
use Zitadel\Auth\ZitadelAuth;

function serviceAccount(ZitadelAuth $auth, string $path): ZitadelTokenSourceInterface
{
    $signer = ZitadelKeyFileSigner::open($path);

    return $auth->tokens->assertion($signer->subject(), $signer);
}
```

## Prove the application with a key instead of a secret

Pass a `ZitadelSignedCredential` as the `credential` option (`private_key_jwt`), and set no client secret. Every token, introspection and revocation request then carries a fresh assertion.

```php
use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\ZitadelAuthOptions;

function signedCredential(string $keyFile): ZitadelAuthOptions
{
    $signer = ZitadelPemSigner::fromFile($keyFile, 'RS256', new ZitadelKeyId('key-1'));

    return new ZitadelAuthOptions(credential: new ZitadelSignedCredential($signer));
}
```

`ZitadelPemSigner` signs with RS256, ES256, ES384 or EdDSA. For a key in a key service, implement `ZitadelSignerInterface`.

## The token of the logged-in user

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;

function userClient(ZitadelAuth $auth, ZitadelUserSession $session, ClientInterface $inner): ClientInterface
{
    return new ZitadelAuthorizedClient($inner, $auth->tokens->session($session), ['https://api.example.com']);
}
```

For a token of one API, see `accessTokenFor` in [sessions](sessions.md).

## Sign requests (RFC 9421)

A `ZitadelProofSenderInterface` adds a signature after the token, so the signature covers it.

```php
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;

function signingClient(
    ClientInterface $inner,
    ZitadelTokenSourceInterface $source,
    ZitadelSignerInterface $signer,
): ClientInterface {
    $proof = new ZitadelHttpSignatureSender($signer, 'agent');

    return new ZitadelAuthorizedClient($inner, $source, ['https://api.example.com'], $proof);
}
```

## Revoke a token

`$auth->tokens->revoke($token)` cancels an access or refresh token (RFC 7009). The token sources give it no more, and the service token is removed from the cache.
