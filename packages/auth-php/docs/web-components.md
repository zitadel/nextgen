# Web components

With the Zitadel web components, the login page is part of your application and the session lives at ZITADEL. This works only with the next generation of ZITADEL, not with v4, and ZITADEL does not support all of it yet. Until it does, a call returns the error of ZITADEL.

`ZitadelHostedSession` reads the session cookie that the components create. `routes()` then also serves `/__nextgen/`, which passes the calls of the components to ZITADEL, and adds the project secret only to the call that completes the login. `/auth/login` and the callback answer 404 in this mode.

```php
use Psr\Clock\ClockInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

function hosted(
    ZitadelAuthConfig $config,
    ZitadelHttp $http,
    ZitadelCacheInterface $cache,
    ZitadelSecret $projectSecret,
    ClockInterface $clock,
): ZitadelAuth {
    $session = new ZitadelHostedSession(new ZitadelProjectId('proj-123'), $projectSecret, $http, $clock);

    return new ZitadelAuth($config, $http, $cache, new ZitadelAuthOptions(
        sessionSource: $session,
        clock: $clock,
        dialect: new ZitadelV5Dialect(),
    ));
}

function serve(ZitadelAuth $auth, ServerRequestInterface $request): ResponseInterface
{
    // Route every path below /auth/ and /__nextgen/ here.
    return $auth->routes()->handle($request);
}
```

The configuration needs the web settings: a redirect address, secrets and a lifetime. Send users without a session to your own login page: `$auth->guards->login('/login')`.

The library ships no front-end code.
