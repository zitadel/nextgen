# zitadel/auth

Login, sessions, API protection and MCP server protection for PHP 8.5 applications that use ZITADEL. It works with any PSR-7, PSR-15, PSR-17 and PSR-18 implementation. The library is not released yet.

## Install

The library is not on Packagist. Add it as a Composer `path` repository, as the applications in `examples/` do, then require it with a PSR-18 client and PSR-17 factories.

```sh
composer require zitadel/auth:@dev guzzlehttp/guzzle nyholm/psr7
```

For an MCP server, also require `mcp/sdk:^0.10`.

## Supported frameworks

| Framework | Package | Tested |
| --- | --- | --- |
| Laravel 12 and 13 | [`zitadel/auth-laravel`](laravel/README.md) | Yes |
| Symfony 7.4 and 8.1 or later | [`zitadel/auth-symfony`](symfony/README.md) | Yes |
| Other PSR-15 frameworks, such as Slim or Mezzio | `zitadel/auth` (built in) | The PSR-15 classes, not inside these frameworks |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

MCP support is part of `zitadel/auth`.

## Quick start

Set the variables under [Configuration](#configuration), create the objects, and send every request through `serve`.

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

## Login

`routes()` serves `/auth/login`, the callback and logout. The login uses the authorization code flow with PKCE. You can also start a login in your own handler. See [docs/login.md](docs/login.md).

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

## Protect routes

A guard decides about a request, and `guards->middleware` turns it into PSR-15 middleware. See [docs/guards.md](docs/guards.md).

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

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

## Protect an API

`resource` accepts bearer tokens for one address. It checks signed tokens locally and asks ZITADEL about opaque ones, which needs a client secret. ZITADEL v4 puts the project ID into `aud`, so set `audiences` to it. The list replaces the resource address. See [docs/api-protection.md](docs/api-protection.md), also for webhooks and signed requests, and [docs/stolen-token-protection.md](docs/stolen-token-protection.md).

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

## Protect an MCP server

`ZitadelMcpEndpoint` is PSR-15 middleware in front of the server of `mcp/sdk`. It checks every token and applies the rule in the `_meta` of each tool, prompt and resource. `metadata()` serves the RFC 9728 document. The [guide to secure an MCP server](docs/mcp.md) covers scopes, tool visibility, policies, bound tokens, sessions and a production checklist. It also covers the MCP client. [examples/mcp](examples/mcp/README.md) is a server that you can run.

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

The endpoint lets a caller without a token list the entries that need no rule or are public, shows in a list only what the caller can call unless `visibleToEveryone` says otherwise, refuses an `Origin` that is not listed in `origins`. A role rule needs an active team in the token. See [docs/mcp.md](docs/mcp.md).

## Sessions and logout

The session is an encrypted cookie by default. Logout is `POST /auth/logout`, so use a form. Back-channel logout needs a stored session. See [docs/sessions.md](docs/sessions.md) and [docs/logout.md](docs/logout.md).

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

## Hosted login

The login can run in the Zitadel web components on your own page, with no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and no client ID. Guard your login page with `$auth->guards->signedOut()` and other pages with `$auth->guards->login()`. `$auth->me($request)` reads the own data of the user. Read [web components](docs/web-components.md), or start from the [example](examples/hosted/README.md).

## Permissions

Roles and scopes come from the token. Other questions go to a decider, and every failure means no. See [docs/permission.md](docs/permission.md).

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

## Configuration

`new ZitadelAuth($config, $http, $cache, $options)` takes four arguments. `ZitadelHttpClient::from($client, $factory)` wraps your PSR-18 client and PSR-17 factory. The client must not follow redirects and must have a time limit. `ZitadelMemoryCache` works in one process only, so under PHP-FPM give `ZitadelRedisCache`, `ZitadelPdoCache` or your own `ZitadelCacheInterface`.

`ZitadelAuthConfig` holds the settings. `ZitadelAuthConfig::fromEnv(getenv(), $scopes, $defaultReturnTo, $leeway)` reads the variables. PHP does not read `.env` itself.

| Setting | Environment variable | Meaning | Default |
| --- | --- | --- | --- |
| `issuer` | `ZITADEL_ISSUER` | The address of ZITADEL, `https` or `http` on loopback | required |
| `clientId` | `ZITADEL_CLIENT_ID` | The ID of your application | required for login, logout and service tokens; not for protecting an API |
| `clientSecret` | `ZITADEL_CLIENT_SECRET` | The secret of a confidential application | none |
| `redirectUrl` | `ZITADEL_REDIRECT_URL` | The callback address; turns on web login | none |
| `secrets` | `ZITADEL_SECRET` | Encrypts cookies and cached tokens, 32 bytes or more, commas rotate | required for web login |
| `lifetime` (idle) | `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends | required for web login |
| `lifetime` (max) | `ZITADEL_SESSION_MAX` | Seconds after which a session ends | required for web login |
| `scopes` | none | Scopes of every login, besides `openid` | `offline_access` |
| `defaultReturnTo` | none | The page after login and logout, a path | `/` |
| `leeway` | none | Accepted clock difference, a `DateInterval` of at most 5 minutes | 60 seconds |
| `projectId` | `ZITADEL_PROJECT_ID` | Without a client ID, turns on the [hosted mode](docs/web-components.md) | none |
| `projectSecret` | `ZITADEL_PROJECT_SECRET` | The secret of the project | required in hosted mode |
| `issuer` | `ZITADEL_URL` | The address of ZITADEL in hosted mode | required in hosted mode |
| `loginPath` | none | Your login page in hosted mode | `/login` |
| `signIn` | none | Account name, purpose and team for that page | empty |
| `trustForwardedHeaders` | none | Read the `X-Forwarded-*` headers of your proxy | off |
| `proxyTimeout` | none | Time limit of a call in hosted mode, applied by your client | 5 seconds |

`ZitadelAuthOptions` replaces parts.

| Option | Meaning | Default |
| --- | --- | --- |
| `sessionSource` | Where sessions live | encrypted cookie |
| `credential` | How the client authenticates | client secret, else public |
| `locker` | Makes one renewal at a time | `ZitadelFileLocker` |
| `clock` | PSR-20 clock | system time |
| `random` | Cryptographic random source | `Random\Engine\Secure` |
| `logger` | PSR-3 logger | no logs |
| `dialect` | ZITADEL version: Nextgen, or `new ZitadelV4Dialect()` for ZITADEL v4 | `ZitadelV5Dialect` (Nextgen) |
| `decider` | Answers questions about actions and objects | none |
| `algorithms` | Accepted signature types | RS256, PS256, ES256, ES384, EdDSA |
| `authorizeSteps` | Own steps of the login request | none |
| `loginHooks` | Own checks after a login | none |
| `mfaAcrValues` | `acr` values that count as a second factor | `mfa` |
| `allowedPrivateHosts` | Hosts that may have a private address | none |
| `tokenVerifier` | Checks access tokens of `guards->reject()` | by the form of the token |
| `serverMetadata` | Server addresses without discovery | discovery |
| `dpop` | An ES256 or EdDSA key: token, introspection and revocation requests and authorized clients send DPoP proofs | none |
| `proofSender` | Signs the calls of the token clients and the MCP client, not with `dpop` | none |
| `logoutReceivers` | Own logout receivers, by the path below `/auth/` | back-channel logout |
| `defaultGuard` | The guard that `defaultGuard()` returns | none |
| `signingKeys` | Keys of the server, so that none are fetched | from discovery |

## Testing

`ZitadelFakeIssuer` is a login server in memory, so a test needs no network. `ZitadelFixedClock` and `ZitadelFixedRandom` make time and random values fixed. For your own parts, extend the contract classes in `Zitadel\Auth\Testkit`. See [docs/testing.md](docs/testing.md).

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

## Examples

| Example | Content | Run |
| --- | --- | --- |
| [web](examples/web/README.md) | Login, profile, admin page, logout | `php -S localhost:3000 -t public public/index.php` |
| [hosted](examples/hosted/README.md) | The [hosted mode](docs/web-components.md): your own login page | `make serve` |
| [api](examples/api/README.md) | An API with a scope and a role | `php -S localhost:3001 -t public public/index.php` |
| [mcp](examples/mcp/README.md) | A to-do MCP server where the token scopes decide who can list, add and delete | `make serve` |

In each folder, run `composer install`, copy `.env.example` to `.env`, fill it in and load it into the environment.

## License

MIT. See [LICENSE](LICENSE).
