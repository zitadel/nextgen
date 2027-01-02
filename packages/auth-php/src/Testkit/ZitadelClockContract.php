<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Psr\Clock\ClockInterface;

/**
 * The rules of a clock (PSR-20).
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelClockContract extends TestCase
{
    abstract protected function createClock(): ClockInterface;

    public function testNeverGoesBack(): void
    {
        $clock = $this->createClock();
        $first = $clock->now();
        usleep(5000);

        self::assertGreaterThanOrEqual($first, $clock->now());
    }
}
