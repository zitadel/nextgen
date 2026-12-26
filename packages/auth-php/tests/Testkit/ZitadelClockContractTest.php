<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Testkit\ZitadelClockContract;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelClockContractTest extends ZitadelClockContract
{
    #[\Override]
    protected function createClock(): ClockInterface
    {
        return new ZitadelFixedClock();
    }
}
