# Sessions

A `ZitadelUserSession` is the login of one person. It never changes: each change gives a new value, which you save.

## Where sessions live

| Source | Cookie holds | Back-channel logout |
| --- | --- | --- |
| `ZitadelCookieSession` (default) | The whole session, sealed, in up to 9 parts | No |
| `ZitadelStoredSession` | The sealed session ID | Yes, when the store implements `ZitadelSessionIndexInterface` |
| `ZitadelHostedSession` | The session token of ZITADEL | No, see [hosted mode](web-components.md) |

`ZitadelStoredSession` takes your store. `ZitadelMemoryStore` is for tests. It keeps at most 100 records per user and 100000 in total, removes expired records on create, and refuses a create over the total limit with `ZitadelStoreUnavailableException`.

```php
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\ZitadelAuthOptions;

function storedSessions(
    ZitadelUserSessionStoreInterface $store,
    ZitadelSecret $secret,
    ZitadelLifetime $lifetime,
    \Psr\Clock\ClockInterface $clock,
): ZitadelAuthOptions {
    // Pass `secure: false` only for `http` on a loopback address.
    return new ZitadelAuthOptions(
        sessionSource: new ZitadelStoredSession($store, new ZitadelSealer([$secret]), $lifetime, $clock),
        clock: $clock,
    );
}
```

The store gets a `ZitadelUserSessionRecord` with sealed data, so it never sees a token. It has four methods: `create`, `read`, `updateIfPresent` and `delete`. `updateIfPresent` must never create a deleted session again. A failing store throws `ZitadelStoreUnavailableException`.

## Read the session

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

function withSession(ZitadelAuth $auth, ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
{
    // Loads and renews the session, and writes the cookies.
    return $auth->sessionMiddleware()->process($request, $handler);
}

function userId(ServerRequestInterface $request): ?string
{
    $session = $request->getAttribute(ZitadelUserSession::class);

    return $session instanceof ZitadelUserSession ? $session->userId->value : null;
}
```

## Renewal

`ZitadelSessions::fresh` renews the access token 30 seconds before it expires. Only one request at a time sends the refresh token, and the others get the same result. When ZITADEL refuses the refresh token, a stored session ends at once, and a cookie session ends after its access token expires, because another server can have renewed it. When ZITADEL cannot be reached, the old session stays, and `accessToken()` throws a temporary error once the token is expired.

`ZitadelLifetime` sets the idle limit and the maximum life. The secrets rotate: the first one encrypts, and every one decrypts.

## Change a session

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\ZitadelAuth;

function withApiToken(ZitadelAuth $auth, ServerRequestInterface $request, ResponseInterface $response): ResponseInterface
{
    [$session, $cookies] = $auth->sessions->fresh($request);
    if ($session === null) {
        return ZitadelCookie::apply($cookies, $response->withStatus(401));
    }
    $api = new ZitadelResourceUrl('https://api.example.com');
    $session = $auth->tokens->accessTokenFor($session, $api);
    $token = $session->accessTokenFor($api);

    // Always save the returned session, because a used refresh token is gone.
    return ZitadelCookie::apply([...$cookies, ...$auth->sessions->save($session)], $response);
}
```

`accessTokenFor` throws `ZitadelConfigInvalidException` for an API that the login did not ask for, and `ZitadelLoginRequiredException` when the session has no refresh token. ZITADEL nextgen grants only the first API of a login. For another API it throws `ZitadelLoginRequiredException` too, and its `loginUrl` starts a login for that API. A new token whose `aud` does not name the API or its project is refused with `ZitadelTokenInvalidException`. ZITADEL has then replaced the refresh token already (ZITADEL v4 also the access token of the login), so save the session of the exception:

```php
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

/** @return list<\Zitadel\Auth\Session\ZitadelCookie> the cookies to set */
function renewFor(ZitadelAuth $auth, ZitadelUserSession $session, ZitadelResourceUrl $api): array
{
    try {
        return $auth->sessions->save($auth->tokens->accessTokenFor($session, $api));
    } catch (ZitadelTokenInvalidException $e) {
        if ($e->session === null) {
            throw $e;
        }

        return $auth->sessions->save($e->session);
    }
}
```

## Switch the team

ZITADEL gives the tokens of another team only through a new login. `switchTeam` returns the session for the active team and throws `ZitadelLoginRequiredException` for another one. Start the new login with the `team` option of [login](login.md).

```php
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

function sameTeam(ZitadelAuth $auth, ZitadelUserSession $session): ZitadelUserSession
{
    return $auth->sessions->switchTeam($session, new ZitadelTeamId('98765'));
}
```
