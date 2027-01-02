<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Own rules after each login. A thrown exception refuses the login.
 */
interface ZitadelLoginHookInterface
{
    public function afterLogin(ZitadelUserSession $session): ZitadelUserSession;
}
