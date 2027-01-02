<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Port;

use Illuminate\Contracts\Cache\Lock;
use Illuminate\Contracts\Cache\LockProvider;
use Illuminate\Contracts\Cache\LockTimeoutException;
use Illuminate\Contracts\Cache\Repository;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Port\ZitadelLockerInterface;

/**
 * The locks of the cache of Laravel.
 *
 * @internal
 */
final readonly class ZitadelLaravelLocker implements ZitadelLockerInterface
{
    public function __construct(private Repository $cache) {}

    /**
     * @template T
     * @param \Closure(): T $job
     * @return T
     */
    #[\Override]
    public function withLock(string $key, int $leaseSeconds, int $waitSeconds, \Closure $job): mixed
    {
        $store = $this->cache->getStore();
        if (!$store instanceof LockProvider) {
            throw new ZitadelConfigInvalidException('cache', 'needs a store with locks');
        }
        try {
            $lock = $store->lock('zitadel:lock:' . $key, $leaseSeconds);
            $lock->block($waitSeconds);
        } catch (LockTimeoutException $e) {
            throw new ZitadelTryAgainException('Another process is doing this.', $e);
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
        try {
            return $job();
        } finally {
            $this->release($lock);
        }
    }

    /**
     * The result of a finished job must not get lost, such as a renewed refresh token. The lease
     * of a lock that was not released ends by itself.
     */
    private function release(Lock $lock): void
    {
        try {
            $lock->release();
        } catch (\Exception) {
        }
    }
}
