<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Symfony\Component\Security\Core\User\UserInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;

/**
 * Maps the caller to the user class of the application, for `getUser()`. It runs in every
 * authenticated request and at login, where an `AuthenticationException` refuses the login.
 */
interface ZitadelUserFactoryInterface
{
    public function create(ZitadelPrincipal $principal): UserInterface;
}
