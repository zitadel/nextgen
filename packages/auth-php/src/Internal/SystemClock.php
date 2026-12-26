<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Clock\ClockInterface;

/**
 * The clock of the system.
 *
 * @internal
 */
final readonly class SystemClock implements ClockInterface
{
    #[\Override]
    public function now(): \DateTimeImmutable
    {
        return new \DateTimeImmutable();
    }
}
