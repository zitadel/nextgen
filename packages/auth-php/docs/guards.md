# Guards

A guard decides about one request: it proceeds, redirects or refuses. `ZitadelGuardMiddleware` turns any guard into PSR-15 middleware. The handler reads the caller from the request attributes `ZitadelPrincipal::class` and `ZitadelUserSession::class`.

| Guard | Lets through |
| --- | --- |
| `login()` | A session. A GET or HEAD request goes to the login, other requests get 401 |
| `reject()` | A session, or an access token when services are allowed. No login starts |
| `role()`, `scope()`, `can()` | A caller with the role, the scope or the permission |
| `stepUp()` | A strong or recent enough login. A browser page load (GET or HEAD that accepts `text/html`) with a session starts a new login, other requests get the challenge |
| `noActor()` | A caller who is not acting for somebody else |
| `all()` | A request that every guard lets through, in order |

`$auth->guards` needs web login. For an API without it, see [API protection](api-protection.md).

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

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

In the [hosted mode](web-components.md), `login()` sends a page load to your login page, and `signedOut('/')` keeps signed-in users away from that page. A guard answers 503 when ZITADEL cannot be asked. A hosted session names no assurance, so `stepUp()` refuses it.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin, also for another subdomain of your site. It answers 403. A request with a token is not affected. A `reject()` guard without web login takes a token only and does not use a session. When a guard lets a token caller through, the request carries no session of a cookie.

A guard that needs a principal runs after `login()` or `reject()`. `can()` needs the `decider` option. Without it, `$auth->guards->can()` throws `ZitadelConfigInvalidException`.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `ZitadelAllGuards` and across stacked guards and middleware. The session middleware refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all.

A guard refuses an option that it would not use with `ZitadelConfigInvalidException`, and `field` names the option: `signIn` of `login()` outside the hosted mode, a `team` on a scope check, `address` or `proofs` of `reject()` without the other or without an expectation, and `expectation`, `proofs` or service `callers` without a token verifier.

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

`reject()` checks tokens locally, so it takes JWT access tokens. It refuses a token that is bound to a key, unless you give `reject()` the public `address` of the API and `proofs` that check that key. See [stolen token protection](stolen-token-protection.md).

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
