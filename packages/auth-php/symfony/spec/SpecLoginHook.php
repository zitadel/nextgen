<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Session\ZitadelUserSession;

/** A hook of an application, which the bundle finds by its interface. */
final class SpecLoginHook implements ZitadelLoginHookInterface
{
    public static int $logins = 0;

    #[\Override]
    public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
    {
        self::$logins++;

        return $session;
    }
}
