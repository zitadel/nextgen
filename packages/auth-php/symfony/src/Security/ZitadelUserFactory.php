<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Symfony\Component\Security\Core\User\UserInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;

/**
 * Makes a `ZitadelUser`.
 */
final readonly class ZitadelUserFactory implements ZitadelUserFactoryInterface
{
    #[\Override]
    public function create(ZitadelPrincipal $principal): UserInterface
    {
        return new ZitadelUser($principal);
    }
}
