# Permissions

One question for roles, scopes and object permissions: may this caller do this?

Roles and scopes are answered from the token, without the network. In ZITADEL v4, roles are on the project of the application; assert the roles on authentication so that the token holds them.

```php
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\ZitadelAuth;

function mayRefund(ZitadelAuth $auth, ZitadelPrincipal $principal): bool
{
    $asAdmin = $auth->can($principal, new ZitadelRole('admin'), new ZitadelTeamId('98765'));
    $byScope = $auth->can($principal, new ZitadelScope('orders:refund'));

    return $asAdmin || $byScope;
}
```

## Object questions

An action or a question about an object needs a decider. `can()` and `canAll()` answer a boolean; `decide()` and `decideAll()` answer each question with its reason. `canAll()` is true only if every object is allowed. Without a decider, all four throw `ZitadelConfigInvalidException`. A decider that answers too few or too many questions makes all four throw `ZitadelServerRefusedException`.

```php
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\ZitadelAuth;

/** @return list<ZitadelAnswer> */
function refunds(ZitadelAuth $auth, ZitadelPrincipal $principal): array
{
    return $auth->canAll($principal, new ZitadelAction('orders.refund'), [
        new ZitadelObjectRef('order', '1'),
        new ZitadelObjectRef('order', '2'),
    ]);
}
```

## Ask a policy decision point (AuthZEN)

`ZitadelAuthZenDecider` uses the OpenID AuthZEN Authorization API 1.0 with a service token. It finds the endpoint through the issuer, or takes `endpoint`. It never caches an answer, and every failure means no. For an OpenFGA server, pass `idEncoding: ZitadelIdEncoding::OpenFga`.

```php
use Zitadel\Auth\AuthZen\ZitadelAuthZenDecider;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

function decider(ZitadelAuth $auth): ZitadelAuthOptions
{
    return new ZitadelAuthOptions(decider: new ZitadelAuthZenDecider($auth, 'https://pdp.example.com'));
}
```

The options go to a second `ZitadelAuth`, which then answers `can()` and the `guards->can()` guard.

## Your own engine

```php
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;

final readonly class OwnerDecider implements ZitadelDeciderInterface
{
    /** @param array<string, string> $owners user ID by order ID */
    public function __construct(private array $owners) {}

    public function decide(array $questions): array
    {
        return array_map(
            fn(ZitadelQuestion $q): ZitadelAnswer => new ZitadelAnswer(
                $q->object !== null && ($this->owners[$q->object->id] ?? null) === $q->principal->id->value,
            ),
            $questions,
        );
    }
}
```

A decider gives one answer for each question, in the same order. A missing or surplus answer never allows anything.
