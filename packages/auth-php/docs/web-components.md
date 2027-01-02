# Web components (hosted mode)

With the Zitadel web components, the login page is part of your application and the session lives at ZITADEL. You need no OIDC client. This works only with the next generation of ZITADEL, not with v4, and ZITADEL does not support all of it yet. Until it does, a call returns the error of ZITADEL. The [hosted example](../examples/hosted) is a whole application.

## Turn it on

Set a project ID and no client ID. The library then reads no OIDC setting.

| Setting | Variable | Meaning | Default |
| --- | --- | --- | --- |
| `issuer` | `ZITADEL_URL` | The address of ZITADEL | required |
| `projectId` | `ZITADEL_PROJECT_ID` | Your project | required |
| `projectSecret` | `ZITADEL_PROJECT_SECRET` | The secret of the project | required |
| `loginPath` | none | Your login page | `/login` |
| `signIn` | none | Account name, purpose and team for the login page | empty |
| `trustForwardedHeaders` | none | Read `X-Forwarded-Host`, `-Proto` and `-For`, only behind a proxy that writes them | off |
| `proxyTimeout` | none | Time limit of a call to ZITADEL, which your PSR-18 client applies | 5 seconds |

The hosted proxy sends `REMOTE_ADDR` on as the address of the caller. Set the `clientAddress` closure of `ZitadelAuthOptions` to send another one.

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\ZitadelAuth;

function hosted(ZitadelHttpClient $http, ZitadelCacheInterface $cache): ZitadelAuth
{
    return new ZitadelAuth(ZitadelAuthConfig::fromEnv(getenv()), $http, $cache);
}

function serve(ZitadelAuth $auth, ServerRequestInterface $request): ResponseInterface
{
    // Route `/auth/logout`, `/__nextgen/` and `/.well-known/oauth-authorization-server/__nextgen/` here.
    return $auth->routes()->handle($request);
}
```

## What the library does

`routes()` passes the calls of the web components to ZITADEL. It adds the project secret only to the call that completes the login, and only when your own page sent it. A call for the OAuth issuer of another project gets 404. `/auth/login`, both callbacks and back-channel logout also answer 404.

The session cookie is `__Host-zitadel_session_{project}`. Over plain HTTP on a loopback address it has no `__Host-` prefix. A session that the server cookie `zitadel_session` holds is copied to it when the browser uses it.

## Guards

`$auth->guards->login()` sends a page load without a session to your login page with `next` and your sign-in options. Other methods get 401. When ZITADEL does not answer, it returns 503 and keeps the cookie. Public pages still render behind the session middleware. `$auth->guards->signedOut('/')` keeps signed-in users away from the login page. A step-up cannot start in this mode, so a step-up guard refuses.

## The user

The session holds `identifier`, `identifierProperty` and `display`. `$auth->me($request)` reads the own data of the user, such as `profile()`, `sessions()`, `passkeys()` and `teams()`. Each call asks ZITADEL.

The library ships no front-end code.
