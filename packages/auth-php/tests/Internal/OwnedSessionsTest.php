<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\TestCase;
use Psr\Log\NullLogger;
use Zitadel\Auth\Internal\OwnedSessions;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class OwnedSessionsTest extends TestCase
{
    public function testDropsTheOldestSessionOfAnOwnerPastTheLimit(): void
    {
        $sessions = $this->sessions();

        for ($i = 0; $i < 100; ++$i) {
            self::assertSame([], $sessions->add('ada', 'key-' . $i, 'raw-' . $i));
        }

        self::assertSame(['raw-0'], $sessions->add('ada', 'key-100', 'raw-100'));
        self::assertSame(['raw-1'], $sessions->add('ada', 'key-101', 'raw-101'));
    }

    public function testAnotherOwnerLosesNoSession(): void
    {
        $sessions = $this->sessions();

        for ($i = 0; $i < 100; ++$i) {
            $sessions->add('ada', 'ada-' . $i, 'ada-raw-' . $i);
        }

        self::assertSame([], $sessions->add('boss', 'boss-0', 'boss-raw-0'));
        self::assertSame(['ada-raw-0'], $sessions->add('ada', 'ada-100', 'ada-raw-100'));
        self::assertSame([], $sessions->add('boss', 'boss-1', 'boss-raw-1'));
    }

    public function testAddingTheSameSessionTwiceKeepsOneEntry(): void
    {
        $sessions = $this->sessions();

        for ($i = 0; $i < 100; ++$i) {
            $sessions->add('ada', 'key-' . $i, 'raw-' . $i);
        }

        self::assertSame([], $sessions->add('ada', 'key-0', 'raw-0'));
        self::assertSame(['raw-1'], $sessions->add('ada', 'key-100', 'raw-100'));
    }

    private function sessions(): OwnedSessions
    {
        $clock = new ZitadelFixedClock(new \DateTimeImmutable('@1700000000'));
        $factory = new Psr17Factory();
        $http = ZitadelHttpClient::from(new ZitadelScriptedTransport(static fn(): Response => new Response()), $factory);
        $services = new ZitadelServices($http, $clock, new \Random\Engine\Secure(), new ZitadelMemoryCache(clock: $clock), new ZitadelFileLocker(), new NullLogger());

        return new OwnedSessions($services);
    }
}
