# zitadel/laravel-auth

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

A global middleware loads and renews the session of every other request.

## Protect routes

```php
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;

Route::get('/account', AccountController::class)->middleware(ZitadelRequire::login());
Route::get('/admin', AdminController::class)->middleware(ZitadelRequire::role('admin', team: 'acme'));
```

`login()` sends a browser to the login and answers 401 to everything else. `role()`, `scope()`, `can()`, `stepUp()` and `noActor()` judge the caller of the session, or of an earlier guard, and answer 401 without one. `reject()` never starts a login. `guard('name')` runs a `ZitadelGuardInterface` of the container, such as your own guard or a protected API:

```php
$this->app->bind('orders-api', fn () => app(ZitadelAuth::class)
    ->resource(new ZitadelResourceUrl('https://api.example.com')));

Route::get('/api/orders', OrdersController::class)->middleware(ZitadelRequire::guard('orders-api'));
```

The guard driver `zitadel` gives `auth:zitadel`, `Auth::guard('zitadel')->user()` and gates. An application that has no route named `login` sends the guests of `auth:zitadel` to `/auth/login`.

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

## Development

- `composer test`: the unit tests.
- `composer spec`: the end-to-end tests. They need Docker.
- `composer lint`: PHPStan (level 10) and the PHP-CS-Fixer check.
