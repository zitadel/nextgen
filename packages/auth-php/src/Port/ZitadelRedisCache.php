<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;

/**
 * A cache in Redis, which several servers share. `addIfAbsent` is one `SET NX EX`, and
 * `addWithinLimit` is one script, which keeps the keys of each owner in a sorted set.
 */
final readonly class ZitadelRedisCache implements ZitadelCacheInterface
{
    private const string ADD_WITHIN_LIMIT = <<<'LUA'
        if redis.call('EXISTS', KEYS[1]) == 1 then
            return 'present'
        end
        local time = redis.call('TIME')
        local now = time[1] * 1000 + math.floor(time[2] / 1000)
        local life = ARGV[1] * 1000
        redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', now)
        if redis.call('ZCARD', KEYS[2]) >= tonumber(ARGV[2]) then
            return 'over_limit'
        end
        redis.call('SET', KEYS[1], '1', 'PX', life)
        redis.call('ZADD', KEYS[2], now + life, KEYS[1])
        if redis.call('PTTL', KEYS[2]) < life then
            redis.call('PEXPIRE', KEYS[2], life)
        end
        return 'added'
        LUA;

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

    #[\Override]
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        try {
            $answer = $this->redis->eval(self::ADD_WITHIN_LIMIT, [$key, $quota->owner, max(1, $lifeSeconds), $quota->limit], 2);
        } catch (\RedisException $e) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.', $e);
        }

        // A script that failed answers false.
        return (is_string($answer) ? ZitadelAddOutcome::tryFrom($answer) : null)
            ?? throw new ZitadelStoreUnavailableException('The cache cannot be used.');
    }
}
