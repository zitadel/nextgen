# Getting started

`zitadel/auth` needs PHP 8.5 and any PSR-18 client with PSR-17 factories. The client must not follow redirects and must have a time limit. These guides use Guzzle and `nyholm/psr7`.

The library is not released yet, so install it from a local path with a Composer `path` repository, as the applications in `examples/` do.

## One object

`ZitadelAuth` holds every part. Build it once for each request, or once for each worker of a long-running server.

```php
use GuzzleHttp\Client;
use Nyholm\Psr7\Factory\Psr17Factory;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\ZitadelAuth;

function auth(ZitadelCacheInterface $cache): ZitadelAuth
{
    $client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);

    return new ZitadelAuth(
        ZitadelAuthConfig::fromEnv(getenv()),
        ZitadelHttpClient::from($client, new Psr17Factory()),
        $cache,
    );
}
```

## Settings

`ZitadelAuthConfig::fromEnv` reads these variables from the array that you give it. PHP does not read a `.env` file itself, so load it into the environment before PHP starts.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | The address of ZITADEL. `https`, or `http` on a loopback host |
| `ZITADEL_CLIENT_ID` | The ID of your application |
| `ZITADEL_CLIENT_SECRET` | The secret of a confidential application. Leave the variable out for a public one |
| `ZITADEL_REDIRECT_URL` | The address of the login callback, such as `https://app.example.com/auth/callback` |
| `ZITADEL_SECRET` | Encrypts cookies, at least 32 bytes. Several values separated by commas rotate the secret |
| `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends |
| `ZITADEL_SESSION_MAX` | Seconds after which a session ends in every case |

The last four variables belong to web login. When any of them is set, all of them are needed. Without them, API protection, service tokens and the login of a command-line tool work: `sessions`, `logout`, `tokens` and `guards->login()` throw `ZitadelConfigInvalidException`. A variable that is set but empty is refused.

The same values can be given in code.

```php
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Identifier\ZitadelClientId;

function config(#[\SensitiveParameter] string $secret): ZitadelAuthConfig
{
    return new ZitadelAuthConfig(
        'https://my-instance.example.com',
        new ZitadelClientId('123456@project'),
        redirectUrl: 'https://app.example.com/auth/callback',
        secrets: [new ZitadelSecret($secret)],
        lifetime: new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
    );
}
```

## The cache

The cache makes sure that a login attempt, a logout message and a webhook are used once, and it keeps signing keys and renewed tokens. PHP-FPM and `php -S` forget their memory after each request, so give a cache that all processes share: `ZitadelRedisCache`, `ZitadelPdoCache`, or your own `ZitadelCacheInterface`. `ZitadelMemoryCache` is for tests and for one long-running process.

```php
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelPdoCache;
use Zitadel\Auth\Port\ZitadelRedisCache;

function redisCache(\Redis $redis): ZitadelCacheInterface
{
    return new ZitadelRedisCache($redis);
}

function databaseCache(\PDO $pdo): ZitadelCacheInterface
{
    return new ZitadelPdoCache($pdo);
}
```

`ZitadelPdoCache` needs one table. Delete old rows now and then; the index makes that read only the old rows.

```sql
CREATE TABLE zitadel_cache (cache_key VARCHAR(255) PRIMARY KEY, value TEXT NOT NULL, expires_at BIGINT NOT NULL, owner VARCHAR(255));
CREATE INDEX zitadel_cache_expires_at ON zitadel_cache (expires_at);
CREATE INDEX zitadel_cache_owner ON zitadel_cache (owner, expires_at);
```

## The lock

Only one request renews the tokens of a session at a time. The default `ZitadelFileLocker` works on one host. With several hosts, give your own `ZitadelLockerInterface` as the `locker` option.

## Check the setup at start

```php
use Zitadel\Auth\ZitadelAuth;

function check(ZitadelAuth $auth): void
{
    // Reads the discovery document and fails when the login server cannot be used.
    $auth->ready();
}
```

## Logs, traces and metrics

Give a PSR-3 logger as the `logger` option. Logs never hold tokens or secrets. When `open-telemetry/api` is installed, the library records spans and metrics whose names are the constants of `ZitadelAttributes`.

## Next

[Login](login.md), [sessions](sessions.md), [logout](logout.md), [guards](guards.md), [API protection](api-protection.md) and [MCP](mcp.md). With FrankenPHP, start from `etc/frankenphp/Caddyfile`.

## Supported frameworks

| Framework | Package | Tested |
| --- | --- | --- |
| Laravel 12 and 13 | [`zitadel/auth-laravel`](../laravel/README.md) | Yes |
| Symfony 7.4 and 8.1 or later | [`zitadel/auth-symfony`](../symfony/README.md) | Yes |
| Other PSR-15 frameworks, such as Slim or Mezzio | `zitadel/auth` (built in) | The PSR-15 classes, not inside these frameworks |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
