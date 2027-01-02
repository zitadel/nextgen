<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Symfony\Component\Security\Core\Exception\CustomUserMessageAuthenticationException;
use Symfony\Component\Security\Core\User\UserInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactoryInterface;

/** An application that lets no one in. */
final class SpecRefusingUsers implements ZitadelUserFactoryInterface
{
    #[\Override]
    public function create(ZitadelPrincipal $principal): UserInterface
    {
        throw new CustomUserMessageAuthenticationException('Not invited.');
    }
}
