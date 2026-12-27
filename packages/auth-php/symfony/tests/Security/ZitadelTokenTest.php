<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\TestCase;
use Symfony\Component\Security\Http\Authenticator\Passport\Badge\UserBadge;
use Symfony\Component\Security\Http\Authenticator\Passport\SelfValidatingPassport;
use Zitadel\Auth\Symfony\Security\ZitadelToken;
use Zitadel\Auth\Symfony\Security\ZitadelUser;
use Zitadel\Auth\Symfony\Tests\Fixtures;

final class ZitadelTokenTest extends TestCase
{
    public function testHoldsThePrincipal(): void
    {
        $principal = Fixtures::principal();
        $passport = new SelfValidatingPassport(new UserBadge('ada', static fn(): ZitadelUser => new ZitadelUser($principal)));
        $passport->setAttribute(ZitadelToken::PRINCIPAL, $principal);

        $token = ZitadelToken::fromPassport($passport, 'main');

        self::assertSame($principal, ZitadelToken::principal($token));
        self::assertNull(ZitadelToken::principal(null));
    }

    public function testRefusesAPassportWithoutAPrincipal(): void
    {
        $this->expectException(\LogicException::class);

        ZitadelToken::fromPassport(new SelfValidatingPassport(new UserBadge('ada')), 'main');
    }
}
