<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelUserSessionTest extends TestCase
{
    public function testGivesTheTokenUntilItExpires(): void
    {
        $clock = new ZitadelFixedClock(100);
        $session = new ZitadelUserSession(new ZitadelSessionId('s'), new ZitadelUserId('u'), new ZitadelTokenSet(new ZitadelAccessToken('a'), 101), 100, 100, $clock);

        self::assertSame('a', $session->accessToken()->reveal());
        $clock->advance(1);
        $this->expectException(ZitadelTryAgainException::class);
        $session->accessToken();
    }

    public function testHasNoTokenForAnUnknownApi(): void
    {
        $session = new ZitadelUserSession(new ZitadelSessionId('s'), new ZitadelUserId('u'), new ZitadelTokenSet(new ZitadelAccessToken('a')), 0, 0, new ZitadelFixedClock());
        $this->expectException(ZitadelLoginRequiredException::class);

        $session->accessTokenFor(new ZitadelResourceUrl('https://api.test'));
    }
}
