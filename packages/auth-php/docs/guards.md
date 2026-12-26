# Guards

A guard decides about one request: it proceeds, redirects or refuses. `ZitadelGuardMiddleware` turns any guard into PSR-15 middleware. The handler reads the caller from the request attributes `ZitadelPrincipal::class` and `ZitadelUserSession::class`.

| Guard | Lets through |
| --- | --- |
| `login()` | A session. A browser that reads a page goes to the login, other requests get 401 |
| `reject()` | A session, or an access token when services are allowed. No login starts |
| `role()`, `scope()`, `can()` | A caller with the role, the scope or the permission |
| `stepUp()` | A strong or recent enough login |
| `noActor()` | A caller who is not acting for somebody else |
| `all()` | A request that every guard lets through, in order |

`$auth->guards` needs web login. For an API without it, see [API protection](api-protection.md).

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\ZitadelAuth;

function deleteOrder(ZitadelAuth $auth, ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
{
    $guards = $auth->guards;
    $guard = $guards->all(
        $guards->login(),
        $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('98765')),
        $guards->noActor(),
        $guards->stepUp(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT5M'))),
    );

    return $guards->middleware($guard)->process($request, $handler);
}
```

A guard that needs a principal runs after `login()` or `reject()`. A `can()` guard without a `decider` option refuses everything.

## An API of a web application

`reject()` answers 401 and never redirects. A service must hold a token, so say what the token must match.

```php
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\ZitadelAuth;

function apiGuard(ZitadelAuth $auth): ZitadelGuardInterface
{
    return $auth->guards->reject(
        [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
        new ZitadelExpectation($auth->config->issuer, [new ZitadelAudience('98765')]),
    );
}
```

`reject()` checks tokens locally, so it takes JWT access tokens. It refuses a token that is bound to a key.

## Write an own guard

```php
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;

final readonly class OfficeHoursGuard implements ZitadelGuardInterface
{
    public function __construct(private \Psr\Clock\ClockInterface $clock) {}

    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
    {
        $hour = (int) $this->clock->now()->format('G');

        return $hour >= 8 && $hour < 18
            ? new ZitadelProceed()
            : new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing);
    }
}
```

Extend `ZitadelGuardContract` to check it, see [own implementations](own-implementations.md).
