<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\SessionCodec;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class SessionCodecTest extends TestCase
{
    public function testKeepsEveryValueAndEndsAtTheLimits(): void
    {
        $clock = new ZitadelFixedClock(1000);
        $lifetime = new ZitadelLifetime(new \DateInterval('PT60S'), new \DateInterval('PT600S'));
        $session = new ZitadelUserSession(
            new ZitadelSessionId('s'),
            new ZitadelUserId('u'),
            new ZitadelTokenSet(new ZitadelAccessToken('a')),
            1000,
            1000,
            $clock,
            team: new ZitadelTeamId('t'),
        )->withResourceTokens(new ZitadelResourceUrl('https://api.test'), new ZitadelTokenSet(new ZitadelAccessToken('b')));
        $json = SessionCodec::encode($session);
        $read = SessionCodec::decode($json, $lifetime, $clock);

        self::assertSame('t', $read?->team?->value);
        self::assertSame('b', $read->accessTokenFor(new ZitadelResourceUrl('https://api.test'))->reveal());
        self::assertSame(1600, SessionCodec::endOfLife($session, $lifetime));
        $clock->advance(60);
        self::assertNull(SessionCodec::decode($json, $lifetime, $clock));
        self::assertNull(SessionCodec::decode('{}', $lifetime, $clock));
    }

    public function testJunkGivesNoSession(): void
    {
        $lifetime = new ZitadelLifetime(new \DateInterval('PT60S'), new \DateInterval('PT600S'));

        self::assertNull(SessionCodec::decode('junk', $lifetime, new ZitadelFixedClock(1000)));
    }
}
