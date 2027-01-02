<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Zitadel\Auth\Failure\ZitadelTryAgainException;

/**
 * Lets one worker at a time do a job for one key.
 */
interface ZitadelLockerInterface
{
    /**
     * @template T
     * @param \Closure(): T $job
     * @return T
     * @throws ZitadelTryAgainException when another worker held the key for the whole wait
     */
    public function withLock(string $key, int $leaseSeconds, int $waitSeconds, \Closure $job): mixed;
}
