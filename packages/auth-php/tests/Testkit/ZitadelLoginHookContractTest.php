<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelLoginHookContract;

final class ZitadelLoginHookContractTest extends ZitadelLoginHookContract
{
    #[\Override]
    protected function createHook(): ZitadelLoginHookInterface
    {
        return new class implements ZitadelLoginHookInterface {
            #[\Override]
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                return $session;
            }
        };
    }

    #[\Override]
    protected function createSession(): ZitadelUserSession
    {
        return new ZitadelUserSession(
            new ZitadelSessionId('s'),
            new ZitadelUserId('u'),
            new ZitadelTokenSet(new ZitadelAccessToken('a')),
            1_700_000_000,
            1_700_000_000,
            new ZitadelFixedClock(1_700_000_000),
        );
    }
}
