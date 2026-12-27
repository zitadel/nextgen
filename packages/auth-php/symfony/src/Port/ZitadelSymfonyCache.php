<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Port;

use Psr\Cache\CacheItemPoolInterface;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelLockerInterface;

/**
 * A cache pool of Symfony. Use a pool that all processes share. A pool has no atomic add, so
 * `addIfAbsent` checks and writes under a lock.
 *
 * @internal
 */
final readonly class ZitadelSymfonyCache implements ZitadelCacheInterface
{
    private const int LEASE_SECONDS = 10;
    private const int WAIT_SECONDS = 5;

    public function __construct(private CacheItemPoolInterface $pool, private ZitadelLockerInterface $locker) {}

    #[\Override]
    public function get(string $key): ?string
    {
        try {
            $item = $this->pool->getItem($this->key($key));
            $value = $item->isHit() ? $item->get() : null;
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }

        return is_string($value) ? $value : null;
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        try {
            $item = $this->pool->getItem($this->key($key))->set($value)->expiresAfter($lifeSeconds);
            $stored = $this->pool->save($item);
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
        if (!$stored) {
            throw ZitadelStoreUnavailableException::because(new \RuntimeException('The cache refused the value.'));
        }
    }

    #[\Override]
    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        return $this->locker->withLock($this->key($key), self::LEASE_SECONDS, self::WAIT_SECONDS, function () use ($key, $lifeSeconds): bool {
            if ($this->get($key) !== null) {
                return false;
            }
            $this->put($key, '1', $lifeSeconds);

            return true;
        });
    }

    /** A key of a pool must not hold characters such as `:` or `/`. */
    private function key(string $key): string
    {
        return 'zitadel.' . hash('sha256', $key);
    }
}
