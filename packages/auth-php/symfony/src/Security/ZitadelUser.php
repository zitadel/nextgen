<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Symfony\Component\Security\Core\User\UserInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;

/**
 * The user of an application without an own user class. ZITADEL roles are not Symfony roles:
 * ask for them with `zitadel.role:<name>`.
 */
final readonly class ZitadelUser implements UserInterface
{
    public function __construct(public ZitadelPrincipal $principal) {}

    #[\Override]
    public function getUserIdentifier(): string
    {
        $id = $this->principal->id->value;

        return $id === '' ? throw new \LogicException('A principal has an ID.') : $id;
    }

    /** @return list<string> `ROLE_USER` for a person and `ROLE_SERVICE` for a service */
    #[\Override]
    public function getRoles(): array
    {
        return [$this->principal->kind === ZitadelPrincipalKind::Service ? 'ROLE_SERVICE' : 'ROLE_USER'];
    }

    /** Required by Symfony 7.4 and gone in Symfony 8. There is no password to erase. */
    #[\Deprecated]
    public function eraseCredentials(): void {}
}
