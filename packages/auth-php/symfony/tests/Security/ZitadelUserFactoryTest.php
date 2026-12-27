<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Symfony\Security\ZitadelUser;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactory;
use Zitadel\Auth\Symfony\Tests\Fixtures;

final class ZitadelUserFactoryTest extends TestCase
{
    public function testMakesAUserOfThePrincipal(): void
    {
        $user = new ZitadelUserFactory()->create($principal = Fixtures::principal());

        self::assertInstanceOf(ZitadelUser::class, $user);
        self::assertSame($principal, $user->principal);
    }
}
