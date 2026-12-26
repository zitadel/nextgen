<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;

/**
 * A cache in Redis, which several servers share. `addIfAbsent` is one `SET NX EX`.
 */
final readonly class ZitadelRedisCache implements ZitadelCacheInterface
{
    public function __construct(private \Redis $redis) {}

    #[\Override]
    public function get(string $key): ?string
    {
        try {
            $value = $this->redis->get($key);
        } catch (\RedisException $e) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.', $e);
        }

        return is_string($value) ? $value : null;
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        try {
            $done = $this->redis->set($key, $value, ['EX' => max(1, $lifeSeconds)]);
        } catch (\RedisException $e) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.', $e);
        }
        if ($done === false) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.');
        }
    }

    #[\Override]
    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        try {
            // Redis answers false when the key is there.
            return $this->redis->set($key, '1', ['NX', 'EX' => max(1, $lifeSeconds)]) === true;
        } catch (\RedisException $e) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.', $e);
        }
    }
}
