<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Port;

use Illuminate\Contracts\Cache\Repository;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelQuota;

/**
 * The cache of Laravel. Use a store that all processes share. `addWithinLimit` needs a store with
 * locks.
 *
 * @internal
 */
final readonly class ZitadelLaravelCache implements ZitadelCacheInterface
{
    private const int LEASE_SECONDS = 10;
    private const int WAIT_SECONDS = 5;

    public function __construct(private Repository $cache) {}

    #[\Override]
    public function get(string $key): ?string
    {
        try {
            $value = $this->cache->get($key);
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }

        return is_string($value) ? $value : null;
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        try {
            $stored = $this->cache->put($key, $value, $lifeSeconds);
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
        try {
            return $this->cache->add($key, '1', $lifeSeconds);
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
    }

    #[\Override]
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        return new ZitadelLaravelLocker($this->cache)->withLock(
            $quota->owner,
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
}
