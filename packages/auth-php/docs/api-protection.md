# API protection

`resource()` describes one API: its address, who may call, and what a token needs. It is a guard, and `document()` serves the protected resource metadata (RFC 9728).

```php
use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\ZitadelAuth;

function orders(
    ZitadelAuth $auth,
    ServerRequestInterface $request,
    RequestHandlerInterface $handler,
    Psr17Factory $factory,
): ResponseInterface
{
    $api = $auth->resource(
        new ZitadelResourceUrl('https://api.example.com'),
        // ZITADEL v4 puts the project ID into `aud`.
        audiences: [new ZitadelAudience('98765')],
        scopes: [new ZitadelScope('orders:read')],
        callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
        problemDetails: true,
    );
    if ($request->getUri()->getPath() === parse_url($api->metadataUrl, PHP_URL_PATH)) {
        return $api->document()->toResponse($factory, $factory);
    }

    return $auth->guards->middleware($api)->process($request, $handler);
}
```

The options of `resource()`:

| Option | Meaning |
| --- | --- |
| `audiences` | Accepted values of `aud`, instead of the address |
| `scopes` | All of them are needed |
| `roles` | All of them are needed, in the active team |
| `callers` | `User`, `Service` or both. The default is `User` |
| `verifier` | How tokens are checked, see below |
| `issuer` | Another login server than the configured one |
| `tokenType` | The `typ` header that a JWT access token must have, none by default. Without it, `at+jwt` is accepted, and a `JWT` of ZITADEL v4 when it has `jti` and no claim of an ID or logout token |
| `problemDetails` | Error bodies as `application/problem+json` (RFC 9457) |
| `proofs` | Further proofs that each request must pass |

A token counts as a person when it has `auth_time`, `acr`, `amr` or `sid`, or when its `client_id` is in its own audience. A `client_id` equal to `sub`, or equal to `username` in a token without `sid`, is the account of a machine, so that token is always a service. Every other token is a service. An API that does not get these claims must list `ZitadelPrincipalKind::Service`.

## Answers

A request without a token gets 401 with `resource_metadata` in `WWW-Authenticate`; a bad or expired token gets 401 with `error="invalid_token"`; a missing scope gets 403 with `error="insufficient_scope"`; a missing role or a wrong kind of caller gets 403; an unreachable server gets 503. A token in the query, or two `Authorization` headers, gets 400 (RFC 6750). A token that is bound to a key (`cnf`) is refused, unless one of the `proofs` checks that key. To accept only tokens that a stolen copy cannot use, add a `ZitadelDPoPChecker` to `proofs`. See [stolen token protection](stolen-token-protection.md).

## Local or at the server

By default a JWT token is checked locally (RFC 9068) with the signing keys of ZITADEL, and any other token by introspection (RFC 7662). ZITADEL v4 access tokens are opaque by default, so the application needs a credential for introspection. `verifiers->remote()` asks ZITADEL for every token, so a revoked token is refused at once. An answer can be reused for a short time.

```php
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\ZitadelAuth;

function payments(ZitadelAuth $auth): ZitadelProtectedResource
{
    return $auth->resource(
        new ZitadelResourceUrl('https://api.example.com/payments'),
        verifier: $auth->verifiers->remote(new \DateInterval('PT10S')),
    );
}
```

## Roles without web login

`$auth->guards` needs web login. An API builds the role guard itself.

```php
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Resource\ZitadelProtectedResource;

function adminOnly(ZitadelProtectedResource $api): ZitadelAllGuards
{
    return new ZitadelAllGuards($api, new ZitadelPermissionGuard(new ZitadelRoleDecider(), new ZitadelRole('admin')));
}
```

## A stronger login for one action (RFC 9470)

`stepUp()` redirects a GET or HEAD request of a session to a new login. For a token, for another method, or without web login, it answers 401 with `error="insufficient_user_authentication"`, `acr_values` and `max_age`.

```php
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\ZitadelAuth;

function transfer(ZitadelAuth $auth, ZitadelProtectedResource $api): ZitadelAllGuards
{
    $assurance = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT5M'));

    // `stepUp` applies the `mfaAcrValues`, the leeway and the web login of the application.
    return $auth->guards->all($api, $auth->guards->stepUp($assurance));
}
```

## Signed requests (RFC 9421)

`ZitadelHttpSignatureChecker` accepts only requests that a known sender signed over the method, the address, the token and the digest of the body. An empty body needs a digest too, except for GET and HEAD. It refuses `multipart` requests, because PHP does not give their bytes. With a replay guard, each signature works once.

```php
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\ZitadelAuth;

function signedOnly(ZitadelAuth $auth, ZitadelPublicKey $sender): ZitadelProtectedResource
{
    $checker = new ZitadelHttpSignatureChecker(
        [$sender],
        $auth->clock(),
        new ZitadelReplayGuard($auth->cache()),
        new \DateInterval('PT1M'),
    );

    return $auth->resource(new ZitadelResourceUrl('https://api.example.com/webhooks'), proofs: [$checker]);
}
```

The checker accepts each signature once. Give the replay guard a cache that all servers share. A cache in memory does not work with PHP-FPM, because each request starts with an empty one.

The introspection answer of the server must have `exp` and `iss`. An answer with the `token_type` `refresh_token` is refused.

The sending side is in [tokens](tokens.md).

## Webhooks of ZITADEL

`ZitadelWebhookVerifier` checks the `ZITADEL-Signature` header and the age of the call, and it accepts each call once. Give it a cache that all servers share. It returns the body.

```php
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
use Zitadel\Auth\ZitadelAuth;

function webhook(ZitadelAuth $auth, ZitadelSecret $signingKey, ServerRequestInterface $request): string
{
    $verifier = new ZitadelWebhookVerifier($signingKey, $auth->clock(), $auth->cache());

    return $verifier->verify($request);
}
```

It throws `ZitadelWebhookInvalidException` for a wrong signature, time or body.

ZITADEL v4 Actions can send the body encrypted (RFC 7516). Give the verifier a `decrypter` and the keys of the issuer. `ZitadelPemDecrypter` accepts `RSA-OAEP-256` and `ECDH-ES+A256KW` with `A256GCM`. The verifier then checks the signed token inside and returns its claims. It refuses a body that is not encrypted. To keep the private key in a key service, implement `ZitadelDecrypterInterface`, and test it with `ZitadelDecrypterContract`.

```php
use Zitadel\Auth\Jose\ZitadelPemDecrypter;

$verifier = new ZitadelWebhookVerifier(
    $signingKey,
    $auth->clock(),
    $auth->cache(),
    decrypter: ZitadelPemDecrypter::fromFile('/run/secrets/webhook.pem'),
    issuerKeys: $auth->keys,
);
```

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. They are used for at most 24 hours after the last successful fetch, so an outage of more than 24 hours refuses all tokens with `server_unavailable`.
