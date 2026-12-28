<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Port;

use Psr\Cache\CacheItemPoolInterface;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Port\ZitadelQuota;

/**
 * A cache pool of Symfony. Use a pool that all processes share. A pool has no atomic add, so
 * `addIfAbsent` checks and writes under a lock, and `addWithinLimit` under a lock of the owner.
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

    #[\Override]
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        return $this->locker->withLock(
            $this->key($quota->owner),
            self::LEASE_SECONDS,
            self::WAIT_SECONDS,
            fn(): ZitadelAddOutcome => $this->count($key, $lifeSeconds, $quota),
        );
    }

    /**
     * Call it under the lock of the owner. The record of the owner holds how many keys end in each
     * second, so that it stays small.
     */
    private function count(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        if ($this->get($key) !== null) {
            return ZitadelAddOutcome::Present;
        }
        $now = time();
        $ends = [];
        $held = 0;
        $stored = json_decode($this->get($quota->owner) ?? '[]', true);
        foreach (is_array($stored) ? $stored : [] as $end => $count) {
            if ($end > $now && is_int($count)) {
                $ends[$end] = $count;
                $held += $count;
            }
        }
        if ($held >= $quota->limit) {
            return ZitadelAddOutcome::OverLimit;
        }
        if (!$this->addIfAbsent($key, $lifeSeconds)) {
            return ZitadelAddOutcome::Present;
        }
        $end = $now + $lifeSeconds;
        $ends[$end] = ($ends[$end] ?? 0) + 1;
        $this->put($quota->owner, json_encode($ends, JSON_THROW_ON_ERROR | JSON_FORCE_OBJECT), (int) max(array_keys($ends)) - $now);

        return ZitadelAddOutcome::Added;
    }

    /** A key of a pool must not hold characters such as `:` or `/`. */
    private function key(string $key): string
    {
        return 'zitadel.' . hash('sha256', $key);
    }
}
