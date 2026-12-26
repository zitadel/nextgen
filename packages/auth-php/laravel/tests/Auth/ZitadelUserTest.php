<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Auth;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Laravel\Auth\ZitadelUser;

final class ZitadelUserTest extends TestCase
{
    public function testIsIdentifiedByTheUserOfZitadel(): void
    {
        $user = self::user();

        self::assertSame('id', $user->getAuthIdentifierName());
        self::assertSame('ada', $user->getAuthIdentifier());
    }

    public function testHasNoPasswordAndNoRememberToken(): void
    {
        $user = self::user();
        $user->setRememberToken('kept nowhere');

        self::assertSame('password', $user->getAuthPasswordName());
        self::assertSame('', $user->getAuthPassword());
        self::assertSame('', $user->getRememberTokenName());
        self::assertSame('', $user->getRememberToken());
    }

    private static function user(): ZitadelUser
    {
        return new ZitadelUser(new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('ada'), new ZitadelClaims([])));
    }
}
