<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Port;

use Illuminate\Contracts\Cache\Repository;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelCacheInterface;

/**
 * The cache of Laravel. Use a store that all processes share.
 *
 * @internal
 */
final readonly class ZitadelLaravelCache implements ZitadelCacheInterface
{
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
}
