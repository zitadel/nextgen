# Logout

## Log out of the application and of ZITADEL

Logout is `POST /auth/logout`, so a link or an image on another site cannot start it. It ends the local session, then ZITADEL ends its session (OpenID Connect RP-Initiated Logout). Register `/auth/logout/callback` of your application as a post logout redirect address.

```html
<form method="post" action="/auth/logout?return_to=/goodbye">
  <button>Log out</button>
</form>
```

The route also cancels the tokens at once (RFC 7009). In code, ask for that with `revokeTokens`.

```php
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\ZitadelAuth;

function logout(ZitadelAuth $auth, ServerRequestInterface $request, ResponseFactoryInterface $responses): ResponseInterface
{
    $options = new ZitadelLogoutStartOptions(returnTo: '/goodbye', revokeTokens: true);

    return $auth->logout->start($request, $options)->toResponse($responses);
}
```

`finish` checks the answer of ZITADEL at the callback; `routes()` does that for you.

In the [hosted mode](web-components.md), the same route ends the session at ZITADEL and clears the cookie, also when ZITADEL does not answer. There is no post logout redirect address and no back-channel logout.

## Cancel one refresh token

```php
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\ZitadelAuth;

function cancel(ZitadelAuth $auth, ZitadelRefreshToken $token): void
{
    $auth->tokens->revoke($token);
}
```

## End sessions when ZITADEL says so

With back-channel logout, ZITADEL sends a signed message to `POST /auth/backchannel-logout`. It needs a session source that can find sessions: `ZitadelStoredSession` with a store that also implements `ZitadelSessionIndexInterface`. `ZitadelMemoryStore` does. Set the address as the back-channel logout URL of the application. Each message is accepted once, so the cache must be shared.

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\ZitadelAuth;

function backChannel(ZitadelAuth $auth, ServerRequestInterface $request): ResponseInterface
{
    return $auth->logout->backChannel()->receive($request);
}
```

With the cookie session, `backChannel()` throws `ZitadelConfigInvalidException`.
