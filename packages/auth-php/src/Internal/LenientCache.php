<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Port\ZitadelCacheInterface;

/**
 * A cache for public documents: one that fails holds nothing and takes nothing. Never use it for
 * replay checks, which must refuse when the store fails.
 *
 * @internal
 */
final readonly class LenientCache
{
    public function __construct(private ZitadelCacheInterface $cache) {}

    public function get(string $key): ?string
    {
        try {
            return $this->cache->get($key);
        } catch (\Throwable) {
            return null;
        }
    }

    public function put(string $key, string $value, int $lifeSeconds): void
    {
        try {
            $this->cache->put($key, $value, $lifeSeconds);
        } catch (\Throwable) {
            return;
        }
    }

    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        try {
            return $this->cache->addIfAbsent($key, $lifeSeconds);
        } catch (\Throwable) {
            return true;
        }
    }
}
