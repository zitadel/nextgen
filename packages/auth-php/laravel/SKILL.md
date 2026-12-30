---
name: zitadel-auth-laravel
description: Add ZITADEL login, logout, route guards and API protection to a Laravel application with the zitadel/auth-laravel package. Use when writing Laravel code that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for Laravel

## Rules

- Use this package and do not write your own middleware or token checks. It connects `zitadel/auth` to Laravel.
- Settings come from `ZITADEL_*` variables in `.env`. Never print or commit their values. Check them with `php artisan zitadel:check`.
- Web login needs `ZITADEL_REDIRECT_URL`, `ZITADEL_SECRET`, `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX`: set all four or none.
- The cache store must have locks, and with several processes it must be shared.
- Logout is `POST /auth/logout` with `@csrf`.

## Routes

The service provider is discovered. It adds `/auth/login`, `/auth/callback`, `/auth/logout`, `/auth/logout/callback` and `/auth/backchannel-logout`.

## Protect routes

```php
use Illuminate\Support\Facades\Route;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;

Route::get('/account', static fn() => 'account')->middleware(ZitadelRequire::login());
Route::get('/admin', static fn() => 'admin')->middleware(ZitadelRequire::role('admin'));
```

`login()` sends a GET or HEAD request to the login and answers 401 to everything else. `Auth::user()` then returns the caller. `scope()`, `can()`, `stepUp()` and `noActor()` work in the same way.

## More

- [README.md](README.md): settings, your own user model, replaced parts and tests with `actingAsZitadel`.
- [examples/web](examples/web/README.md): a runnable application.
- [The main library](../SKILL.md): API protection, permissions and MCP.

## Protection settings

- `zitadel.resources` with `ZitadelRequire::api('<name>')` protects an API and publishes its metadata.
- Inject `ZitadelReplayGuard` for signature checks and `ZitadelWebhookVerifier` for webhooks. Their cache store (`replay_store`) must be shared.
- Inject `ZitadelMcpEndpointFactory` for an MCP server. Set `mcp.origins` for browser clients of another origin.
- Bind `ZitadelDeciderInterface` for `zitadel.action:` abilities.

For DPoP (RFC 9449), name a `ZitadelDPoPChecker` service in the `proofs` of an API, and set the `dpop` option to send proofs. See `../docs/stolen-token-protection.md`.
