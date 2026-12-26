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
}
