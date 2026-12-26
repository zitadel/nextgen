<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelLoginResultTest extends AuthTestCase
{
    public function testCarriesSessionCookiesAndAddress(): void
    {
        $result = $this->logIn($this->auth(), returnTo: '/orders');

        self::assertSame('/orders', $result->returnTo->toString());
        self::assertNotSame([], $result->cookies);
        self::assertSame('user-1', $result->session->userId->value);
    }
}
