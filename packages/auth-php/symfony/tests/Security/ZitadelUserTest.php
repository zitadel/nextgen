<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Symfony\Security\ZitadelUser;
use Zitadel\Auth\Symfony\Tests\Fixtures;

final class ZitadelUserTest extends TestCase
{
    public function testNamesTheCallerAndNoRoleOfZitadel(): void
    {
        $user = new ZitadelUser(Fixtures::principal(['admin' => ['acme']]));

        self::assertSame('ada', $user->getUserIdentifier());
        self::assertSame(['ROLE_USER'], $user->getRoles());
    }

    public function testAServiceIsNoUser(): void
    {
        $user = new ZitadelUser(Fixtures::principal(kind: ZitadelPrincipalKind::Service));

        self::assertSame(['ROLE_SERVICE'], $user->getRoles());
    }
}
