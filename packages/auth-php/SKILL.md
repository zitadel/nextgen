---
name: zitadel-auth-php
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server protection to a PHP 8.5 application with the zitadel/auth library. Use when writing PHP code that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for PHP

## Supported frameworks

| Framework | Package |
| --- | --- |
| Every PSR-15 framework, such as Slim or Mezzio | `zitadel/auth` (built in) |
| Laravel 12 and 13 | `zitadel/auth-laravel`, see `laravel/SKILL.md` |
| Symfony 7.4 and 8.1 or later | `zitadel/auth-symfony`, see `symfony/SKILL.md` |

MCP support is part of `zitadel/auth`. In a Laravel or Symfony application, use its package and do not write your own middleware.

## Rules

- PHP 8.5 with strict types. Read the signature in `src/` before you use a class. Public names start with `Zitadel`.
- The PSR-18 client must not follow redirects and must have a time limit.
- Never print tokens or secrets. Keep them in `.env`. `fromEnv` needs `getenv()`, and PHP does not read `.env`.
- Under PHP-FPM give a shared cache, never `ZitadelMemoryCache`.
- ZITADEL v4: set `audiences` to the project ID, and give the API a client secret, because access tokens are opaque. The list replaces the resource address.
- A `client_id` equal to `sub`, or equal to `username` in a token without `sid`, is a machine, so the caller is a service. Otherwise a token with `auth_time`, `acr`, `amr` or `sid`, or with its `client_id` in `aud`, is a person.
- Do not write your own token checks. Use a guard, a resource or the endpoint.
- A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.
- Logout is `POST`.

## Getting started

Require `zitadel/auth` (a Composer `path` repository until it is released), a PSR-18 client and PSR-17 factories. Set the variables that the Configuration section of the README lists.

```php
use GuzzleHttp\Client;
use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\ZitadelAuth;

function setup(ZitadelCacheInterface $cache): ZitadelAuth
{
    $client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);

    return new ZitadelAuth(
        ZitadelAuthConfig::fromEnv(getenv()),
        ZitadelHttpClient::from($client, new Psr17Factory()),
        $cache,
    );
}

/** The one entry point: the library's routes, then your application behind a login. */
function serve(ZitadelAuth $auth, ServerRequestInterface $request, RequestHandlerInterface $app): ResponseInterface
{
    if (str_starts_with($request->getUri()->getPath(), '/auth/')) {
        return $auth->routes()->handle($request);
    }

    return $auth->guards->middleware($auth->guards->login())->process($request, $app);
}
```

Details: [getting started](docs/getting-started.md).

## Login

`routes()` serves `/auth/login`, the callback and logout.

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelPrompt;
use Zitadel\Auth\ZitadelAuth;

function startLogin(ZitadelAuth $auth, ResponseFactoryInterface $responses): ResponseInterface
{
    $redirect = $auth->login->start(new ZitadelLoginStartOptions(returnTo: '/orders', prompt: ZitadelPrompt::Login));
    $response = $responses->createResponse(302)->withHeader('Location', $redirect->location->toRawString());
    foreach ($redirect->cookies as $cookie) {
        $response = $response->withAddedHeader('Set-Cookie', $cookie->toHeader());
    }

    return $response;
}
```

Details: [login](docs/login.md), [web components](docs/web-components.md).

For the hosted mode (your own login page with the web components and no OIDC client), set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and no client ID. Route `/auth/logout`, `/__nextgen/` and `/.well-known/oauth-authorization-server/__nextgen/` to `$auth->routes()`. Guard the login page with `$auth->guards->signedOut()`, other pages with `$auth->guards->login()`, and read the user with `$auth->me($request)`.

## Protect routes

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\ZitadelAuth;

function adminWithRecentMfa(ZitadelAuth $auth, ServerRequestInterface $request, RequestHandlerInterface $app): ResponseInterface
{
    $guards = $auth->guards;
    $guard = $guards->all(
        $guards->login(),
        $guards->role(new ZitadelRole('admin')),
        $guards->stepUp(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT5M'))),
    );

    return $guards->middleware($guard)->process($request, $app);
}
```

A browser page load (a GET or HEAD request that accepts `text/html` and carries no `Authorization` header) without a session goes to the login page. Any other request gets 401 with a `WWW-Authenticate` challenge, so an API never receives a redirect.

A guard refuses a write with a session cookie from another origin with 403, so call such a route with a token.

Details: [guards](docs/guards.md).

## Protect an API

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\ZitadelAuth;

function api(ZitadelAuth $auth, ServerRequestInterface $request, RequestHandlerInterface $app): ResponseInterface
{
    $api = $auth->resource(
        new ZitadelResourceUrl('https://api.example.com'),
        audiences: [new ZitadelAudience('98765')],
        scopes: [new ZitadelScope('orders:read')],
        callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
    );

    return $auth->guards->middleware($api)->process($request, $app);
}
```

Details: [API protection](docs/api-protection.md), [tokens](docs/tokens.md).

## Protect an MCP server

```php
use Mcp\Server\Capability\Registry;
use Zitadel\Auth\Policy;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\ZitadelAuth;

/** Give the endpoint and the MCP server the same registry. */
function endpoint(ZitadelAuth $auth, Registry $registry): ZitadelMcpEndpoint
{
    return new ZitadelMcpEndpoint(
        $auth,
        $registry,
        new ZitadelResourceUrl('https://mcp.example.com/mcp'),
        audiences: [new ZitadelAudience('98765')],
    );
}

/**
 * The rule of one entry, for its `_meta`.
 *
 * @return array<string, mixed>
 */
function deleteRule(): array
{
    return Policy\scopes('todos:delete');
}
```

Details and the production checklist: [Secure an MCP server](docs/mcp.md).

The endpoint lets a caller without a token list the entries that need no rule or are public, shows in a list only what the caller can call unless `visibleToEveryone` says otherwise, refuses an `Origin` that is not listed in `origins`. A role rule needs an active team in the token. `ZitadelHttpSignatureChecker` and `ZitadelDPoPChecker` need a `ZitadelReplayGuard` and `ZitadelWebhookVerifier` needs a cache, both shared by all servers.

## Tokens bound to a key

DPoP (RFC 9449) binds a token to a key, and every request carries a proof that is signed with that key. Read `docs/stolen-token-protection.md` before you use it. To send proofs, pass an ES256 or EdDSA signer as `new ZitadelAuthOptions(dpop: $signer)`. Token, introspection and revocation requests then carry them. To check them, add a checker to the `proofs` of an API:

```php
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\ZitadelAuth;

function dpopApi(ZitadelAuth $auth, ClockInterface $clock): ZitadelProtectedResource
{
    $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($auth->cache()), $clock);

    return $auth->resource(new ZitadelResourceUrl('https://api.example.com'), proofs: [$checker]);
}
```

One user and client can hold 5000 unexpired proofs, set with `maxProofsPerUser`. The next proof gets 429 `proof_limit_reached`. A store of your own implements `addWithinLimit` of `ZitadelCacheInterface` in one atomic step.

## Sessions and logout

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * Loads and renews the session, without requiring one. A cross-site write gets no session. The
 * cookies of a renewal reach the browser only on a response that comes out of this middleware, so an
 * error middleware of the application goes inside it, where it turns the exception into a response.
 */
function withSession(ZitadelAuth $auth, ServerRequestInterface $request, RequestHandlerInterface $app): ResponseInterface
{
    return $auth->sessionMiddleware()->process($request, $app);
}

/** Keeps sessions in your store, so that they can be ended from outside. */
function stored(ZitadelAuthConfig $config, ZitadelUserSessionStoreInterface $store, \Psr\Clock\ClockInterface $clock): ZitadelAuthOptions
{
    $lifetime = $config->lifetime ?? throw new \LogicException('Web login is not configured.');

    return new ZitadelAuthOptions(
        sessionSource: new ZitadelStoredSession($store, new ZitadelSealer($config->secrets), $lifetime, $clock),
    );
}

/** The endpoint that ZITADEL calls; `routes()` serves it as well. */
function backChannel(ZitadelAuth $auth, ServerRequestInterface $request): ResponseInterface
{
    return $auth->logout->backChannel()->receive($request);
}
```

Details: [sessions](docs/sessions.md), [logout](docs/logout.md).

## Permissions

```php
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/** Questions about an object need a decider of your own, such as a service that answers them. */
function options(ZitadelDeciderInterface $decider): ZitadelAuthOptions
{
    return new ZitadelAuthOptions(decider: $decider);
}

function isAdmin(ZitadelAuth $auth, ZitadelPrincipal $principal): bool
{
    return $auth->can($principal, new ZitadelRole('admin'));
}

function mayRefund(ZitadelAuth $auth, ZitadelPrincipal $principal): bool
{
    return $auth->can($principal, new ZitadelAction('orders.refund'), object: new ZitadelObjectRef('order', '1'));
}
```

Details: [permission](docs/permission.md).

## Errors

Every exception implements `ZitadelAuthExceptionInterface` with `errorCode` and `temporary`. A temporary error means that the same call can work later.

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Zitadel\Auth\Failure\ZitadelAuthExceptionInterface;
use Zitadel\Auth\Failure\ZitadelProblem;

function toResponse(
    ZitadelAuthExceptionInterface $e,
    ResponseFactoryInterface $responses,
    StreamFactoryInterface $streams,
): ResponseInterface {
    $status = $e->errorCode->httpStatus();

    return new ZitadelProblem(null, 'authentication failed', $status, extensions: ['code' => $e->errorCode->value])
        ->toResponse($responses, $streams);
}
```

Details: [errors](docs/errors.md).

## Testing

```php
use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\ZitadelAuth;

function fakeAuth(ZitadelFakeIssuer $issuer): ZitadelAuth
{
    return new ZitadelAuth(
        $issuer->config(),
        ZitadelHttpClient::from($issuer->httpClient(), new Psr17Factory()),
        new ZitadelMemoryCache(),
    );
}

/** A request of an administrator. The token is for the address of the request. */
function adminRequest(ZitadelFakeIssuer $issuer): ServerRequestInterface
{
    return $issuer->user('alice')
        ->withRole(new ZitadelRole('admin'))
        ->request(new Psr17Factory(), 'GET', 'https://api.example.com');
}
```

Details: [testing](docs/testing.md), [own implementations](docs/own-implementations.md).
