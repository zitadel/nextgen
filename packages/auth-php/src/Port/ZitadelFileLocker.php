<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;

/**
 * A lock over `flock`, for one host only.
 *
 * The operating system releases the lock when the process ends, so the lease time is not used.
 */
final readonly class ZitadelFileLocker implements ZitadelLockerInterface
{
    private const int PAUSE_MICROSECONDS = 20_000;

    private string $directory;

    public function __construct(?string $directory = null)
    {
        $this->directory = $directory ?? sys_get_temp_dir();
    }

    #[\Override]
    public function withLock(string $key, int $leaseSeconds, int $waitSeconds, \Closure $job): mixed
    {
        $path = $this->directory . '/zitadel-' . hash('sha256', $key) . '.lock';
        // The warning is turned into the exception below.
        $handle = @fopen($path, 'c');
        if ($handle === false) {
            throw new ZitadelStoreUnavailableException('The lock file cannot be opened.');
        }

        try {
            $deadline = hrtime(true) + $waitSeconds * 1_000_000_000;
            while (!flock($handle, LOCK_EX | LOCK_NB)) {
                if (hrtime(true) >= $deadline) {
                    throw new ZitadelTryAgainException('Another worker holds the lock.');
                }
                usleep(self::PAUSE_MICROSECONDS);
            }

            return $job();
        } finally {
            fclose($handle);
        }
    }
}
