<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * The rules of a login hook.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelLoginHookContract extends TestCase
{
    abstract protected function createHook(): ZitadelLoginHookInterface;

    /** The session of a user who just logged in. */
    abstract protected function createSession(): ZitadelUserSession;

    public function testDoesNotChangeTheUser(): void
    {
        $session = $this->createSession();

        $result = $this->createHook()->afterLogin($session);

        self::assertSame($session->id->value, $result->id->value);
        self::assertSame($session->userId->value, $result->userId->value);
    }
}
