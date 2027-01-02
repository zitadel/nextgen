<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Port;

use Symfony\Component\Lock\LockFactory;
use Symfony\Component\Lock\SharedLockInterface;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;

/**
 * The locks of `symfony/lock`. With more than one server, the lock store must be shared.
 *
 * @internal
 */
final readonly class ZitadelSymfonyLocker implements ZitadelLockerInterface
{
    private const int POLL_MICROSECONDS = 20_000;

    public function __construct(private LockFactory $locks) {}

    /** The locks of the application, or files of this machine when `framework.lock` is off. */
    public static function create(?LockFactory $locks): ZitadelLockerInterface
    {
        return $locks === null ? new ZitadelFileLocker() : new self($locks);
    }

    /**
     * @template T
     * @param \Closure(): T $job
     * @return T
     */
    #[\Override]
    public function withLock(string $key, int $leaseSeconds, int $waitSeconds, \Closure $job): mixed
    {
        $lock = $this->locks->createLock('zitadel:lock:' . $key, $leaseSeconds, false);
        $this->acquire($lock, $waitSeconds);
        try {
            return $job();
        } finally {
            $this->release($lock);
        }
    }

    /** A blocking `acquire` of Symfony has no time limit, so this one asks again and again. */
    private function acquire(SharedLockInterface $lock, int $waitSeconds): void
    {
        $deadline = hrtime(true) + $waitSeconds * 1_000_000_000;
        try {
            while (!$lock->acquire()) {
                if (hrtime(true) >= $deadline) {
                    throw new ZitadelTryAgainException('Another process is doing this.');
                }
                usleep(self::POLL_MICROSECONDS);
            }
        } catch (ZitadelTryAgainException $e) {
            throw $e;
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
    }

    /**
     * The result of a finished job must not get lost, such as a renewed refresh token. The lease
     * of a lock that was not released ends by itself.
     */
    private function release(SharedLockInterface $lock): void
    {
        try {
            $lock->release();
        } catch (\Exception) {
        }
    }
}
