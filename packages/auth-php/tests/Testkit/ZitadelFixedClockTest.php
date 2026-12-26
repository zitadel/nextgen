<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelFixedClockTest extends TestCase
{
    public function testMovesByHand(): void
    {
        $clock = new ZitadelFixedClock(10);
        $clock->advance(5);

        self::assertSame(15, $clock->now()->getTimestamp());
    }
}
