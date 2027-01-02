<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\SystemClock;

final class SystemClockTest extends TestCase
{
    public function testGivesTheTimeOfTheSystem(): void
    {
        self::assertEqualsWithDelta(time(), new SystemClock()->now()->getTimestamp(), 2);
    }
}
