<?php

declare(strict_types=1);

namespace Zitadel\Auth\Config;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * The idle limit and the maximum life of a session.
 */
final readonly class ZitadelLifetime
{
    /**
     * @throws ZitadelConfigInvalidException when a limit is not positive, or idle is longer than max
     */
    public function __construct(
        public \DateInterval $idle,
        public \DateInterval $max,
    ) {
        $start = new \DateTimeImmutable('@0');
        $idleEnd = $start->add($idle);
        $maxEnd = $start->add($max);
        if ($idleEnd <= $start) {
            throw new ZitadelConfigInvalidException('lifetime.idle', 'must be positive');
        }
        if ($maxEnd <= $start) {
            throw new ZitadelConfigInvalidException('lifetime.max', 'must be positive');
        }
        if ($idleEnd > $maxEnd) {
            throw new ZitadelConfigInvalidException('lifetime.idle', 'must not be longer than lifetime.max');
        }
    }
}
