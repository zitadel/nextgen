<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Psr\Clock\ClockInterface;

/**
 * A clock that a test moves by hand.
 */
final class ZitadelFixedClock implements ClockInterface
{
    private int $time;

    public function __construct(\DateTimeImmutable|int $now = 1_800_000_000)
    {
        $this->time = is_int($now) ? $now : $now->getTimestamp();
    }

    #[\Override]
    public function now(): \DateTimeImmutable
    {
        return new \DateTimeImmutable('@' . $this->time);
    }

    public function advance(\DateInterval|int $by): void
    {
        $this->time = is_int($by) ? $this->time + $by : $this->now()->add($by)->getTimestamp();
    }
}
