<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

/**
 * A shared cache with an expiry for each entry. A failure throws `ZitadelStoreUnavailableException`.
 */
interface ZitadelCacheInterface
{
    public function get(string $key): ?string;

    public function put(string $key, string $value, int $lifeSeconds): void;

    /** Atomically claims a key. False means that it was already there. */
    public function addIfAbsent(string $key, int $lifeSeconds): bool;

    /**
     * Adds the key if it is absent and its owner holds fewer unexpired keys than the limit. The
     * checks and the add are one atomic step over all servers that share the cache. A key that is
     * present answers `Present`, also at the limit. An unexpired key is never removed to make room.
     */
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome;
}
