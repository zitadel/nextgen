# zitadel/auth-laravel

Login, sessions, logout, route guards and API protection with ZITADEL for Laravel. It connects the library `zitadel/auth` to Laravel and adds no security checks of its own.

This package is not released.

## Requirements

- PHP 8.5 with `ext-hash` and `ext-openssl`
- Laravel 12 (until the end of its security support) or Laravel 13
- A cache store with locks, such as `redis`, `database`, `file`, `memcached` or `array`. With more than one process or server, it must be shared.

## Setup

The service provider is discovered. Set these variables in `.env`:

```dotenv
ZITADEL_ISSUER=
ZITADEL_CLIENT_ID=
ZITADEL_CLIENT_SECRET=
ZITADEL_REDIRECT_URL=
ZITADEL_SECRET=
ZITADEL_SESSION_IDLE=
ZITADEL_SESSION_MAX=
```

`ZITADEL_CLIENT_SECRET` is left unset for a public client. The last four belong to web login: set all of them, or none for an application that only protects an API. `ZITADEL_SECRET` has at least 32 bytes, and several secrets are separated by commas. The session times are whole seconds; there is no default.

The settings are checked at first use, so `composer install` and `config:cache` work without them. Check them in your deploy pipeline:

```sh
php artisan zitadel:check
```

`php artisan vendor:publish --tag=zitadel-config` and `--tag=zitadel-routes` copy the settings and the routes into your application.

## Routes

| Route | Purpose |
| --- | --- |
| `GET /auth/login` | Starts a login. `?return_to=/path` returns there. |
| `GET /auth/callback` | The path of `ZITADEL_REDIRECT_URL`. |
| `POST /auth/logout` | Logs out. The form needs `@csrf`. |
| `GET /auth/logout/callback` | The return from ZITADEL after a logout. |
| `POST /auth/backchannel-logout` | Logout messages of ZITADEL, without CSRF check. |
| `/__nextgen/*` | The proxy of the hosted login, without CSRF check. |
| `/.well-known/oauth-authorization-server/__nextgen/oauth/{project}` | The metadata of the OAuth issuer, in hosted mode. |

The routes are next to the callback. With a callback outside `/auth/`, the paths move with it.

A global middleware loads and renews the session of every other request.

## Hosted mode

Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and no client ID. The login page is then your own page at `login_path` of `config/zitadel.php`, `/login` by default. Guard it with `ZitadelRequire::signedOut()`, and guard other routes with `ZitadelRequire::login()`. The keys `sign_in`, `trust_forwarded_headers` and `proxy_timeout` are also in that file. Read [hosted mode](../docs/web-components.md).

Use `ZitadelRequire::login()` on these routes, not `auth:zitadel`. If your application has a route named `login`, `auth:zitadel` sends a guest there without `next` and your sign-in options, and it does not answer 503 when ZITADEL is down.

A controller reads the own data of the user with the adapter:

```php
use Illuminate\Http\Request;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

function profile(Request $request, ZitadelAuth $auth, ZitadelRequestAdapter $adapter): array
{
    return $auth->me($adapter->toPsr($request))?->profile() ?? [];
}
```

In this mode, a logout does not send the Laravel `Logout` event, because the library does not ask ZITADEL for the user first.

## Protect routes

```php
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;

Route::get('/account', AccountController::class)->middleware(ZitadelRequire::login());
Route::get('/admin', AdminController::class)->middleware(ZitadelRequire::role('admin', team: 'acme'));
```

`login()` sends a GET or HEAD request to the login and answers 401 to everything else. `stepUp()` sends a GET or HEAD request of a session to a new login. `role()`, `scope()`, `can()`, `stepUp()` and `noActor()` judge the caller of the session, or of an earlier guard, and answer 401 without one. `reject()` never starts a login. A write with a session cookie from another origin gets 403, and 401 with `auth:zitadel`. `guard('name')` runs a `ZitadelGuardInterface` of the container, such as your own guard or a protected API:

```php
$this->app->bind('orders-api', fn () => app(ZitadelAuth::class)
    ->resource(new ZitadelResourceUrl('https://api.example.com')));

Route::get('/api/orders', OrdersController::class)->middleware(ZitadelRequire::guard('orders-api'));
```

The guard driver `zitadel` gives `auth:zitadel`, `Auth::guard('zitadel')->user()` and gates. An application that has no route named `login` sends the guests of `auth:zitadel` to `/auth/login`.

`api('orders')` guards a route with a protected API of the settings:

```php
// config/zitadel.php
'resources' => ['orders' => ['url' => 'https://api.example.com', 'scopes' => ['orders:read']]],

// routes/api.php
Route::get('/api/orders', OrdersController::class)->middleware(ZitadelRequire::api('orders'));
```

An entry has `url`, `audiences`, `roles`, `scopes`, `callers` (`user`, `service`), `proofs` (container names of proof checkers), `remote`, `problem_details` and `token_type`. The library serves its metadata (RFC 9728) under `/.well-known/oauth-protected-resource`. The API is also `app('zitadel.resource.orders')`.

`Gate` and `@can` know these permissions:

| Ability | Argument |
| --- | --- |
| `zitadel.role:<role>` | a team ID, for that team. Else the team of the user. |
| `zitadel.scope:<scope>` | |
| `zitadel.action:<action>` | a `ZitadelObjectRef` |
| `zitadel.mfa`, `zitadel.step_up:<name>` | the name of an entry of `assurances` |
| `zitadel.no_actor` | |

A controller can type-hint `?ZitadelPrincipal` or `?ZitadelUserSession` behind a guard of this package.

## Signed requests and webhooks

For DPoP (RFC 9449), bind a `ZitadelDPoPChecker` in the container and name it in `proofs`. Give it the `ZitadelReplayGuard` of the container. To send proofs, set the `dpop` option of a bound `ZitadelAuthOptions`. See [stolen token protection](../docs/stolen-token-protection.md).

A signed message is accepted once. The library remembers it in the cache store `replay_store`, which is the default store of Laravel. All servers must share it, so do not use `array` in production. Inject `ZitadelReplayGuard` into your own `ZitadelHttpSignatureChecker`, and name that checker in `proofs`. The guard gets the body of the request, so a changed body is refused. PHP does not give the raw body of a `multipart/form-data` request, so the checker refuses such requests.

With `ZITADEL_WEBHOOK_KEY` set, inject `ZitadelWebhookVerifier`:

```php
$body = $verifier->verify($adapter->toPsrWithBody($request));
```

`$adapter` is the `ZitadelRequestAdapter`. For encrypted bodies, bind `ZitadelDecrypterInterface`.

## MCP server

To secure an MCP server (scopes, visibility, policies and a checklist), read the [guide](https://github.com/zitadel/nextgen/blob/main/packages/auth-php/docs/mcp.md).

Install `mcp/sdk`, and inject `ZitadelMcpEndpointFactory`. `create()` returns the PSR-15 middleware for the transport of the server. The endpoint answers 403 to a browser page of another origin. Name further origins of browser clients in `mcp.origins`. A caller without a token may list the entries that are public or have no rule and no mapping; pass `anonymousListing: false` to turn that off, or `visibleToEveryone: true`, or set `mcp.visible_to_everyone`, to list every entry to every caller who can list.

## Decision point

`zitadel.action:` and `ZitadelRequire::can()` need a decision point. Set `authzen.endpoint` for an AuthZEN server, or bind `ZitadelDeciderInterface`. Tag your own login hooks `zitadel.login_hook` and authorize steps `zitadel.authorize_step`.

## Your user model

`Auth::user()` returns a `ZitadelUser`. To return your own model, bind a resolver. It runs at login, where an exception refuses the login, and in every request that asks for the user.

```php
final readonly class EloquentUsers implements ZitadelUserResolverInterface
{
    public function resolve(ZitadelPrincipal $principal): Authenticatable
    {
        return User::updateOrCreate(['zitadel_id' => $principal->id->value]);
    }
}

$this->app->singleton(ZitadelUserResolverInterface::class, EloquentUsers::class);
```

The events `Illuminate\Auth\Events\Login` and `Logout` are dispatched.

## Replace a part

The session lives in an encrypted cookie that the Zitadel libraries of other languages can read. To keep it on the server, which back-channel logout needs:

```php
$this->app->singleton(ZitadelUserSessionStoreInterface::class, ZitadelLaravelSessionStore::class);
```

The provider also uses your binding of `ZitadelUserSessionSourceInterface`, `ZitadelCacheInterface`, `ZitadelLockerInterface`, `ZitadelDeciderInterface`, `ZitadelAuthOptions` and of the PSR-18 client `zitadel.client`. That client must not follow redirects and must have a time limit.

## Test your application

```php
use Zitadel\Auth\Laravel\Testing\InteractsWithZitadel;

final class OrdersTest extends TestCase
{
    use InteractsWithZitadel;

    public function testAnAdminSeesTheOrders(): void
    {
        $this->actingAsZitadel('ada', roles: ['admin'], team: 'acme')->get('/admin')->assertOk();
    }
}
```

No request goes over the network. The trait needs PHPUnit, and settings that you did not set get test values.

## Example

[examples/web](examples/web/README.md) is a small application with login, a protected page and logout. `make serve` in that folder runs it against a mock login server.

## Development

- `composer test`: the unit tests.
- `composer spec`: the end-to-end tests. They need Docker.
- `composer lint`: PHPStan (level 10) and the PHP-CS-Fixer check.
