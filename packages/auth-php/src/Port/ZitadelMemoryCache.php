<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;

/**
 * A cache in the memory of one process.
 *
 * Under PHP-FPM it lives for one request only, so use a shared cache for replay protection.
 * When it is full, a new key is refused with `ZitadelStoreUnavailableException` until an entry
 * expires: an entry is never dropped early, so a replay check fails closed.
 */
final class ZitadelMemoryCache implements ZitadelCacheInterface
{
    /** @var array<string, array{string, int}> */
    private array $entries = [];

    public function __construct(
        private readonly int $maxEntries = 100_000,
        private readonly ?ClockInterface $clock = null,
    ) {
        if ($maxEntries < 1) {
            throw new ZitadelConfigInvalidException('maxEntries', 'must be positive');
        }
    }

    #[\Override]
    public function get(string $key): ?string
    {
        $entry = $this->entries[$key] ?? null;
        if ($entry === null) {
            return null;
        }
        if ($entry[1] <= $this->now()) {
            unset($this->entries[$key]);

            return null;
        }

        return $entry[0];
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        if (!isset($this->entries[$key])) {
            $this->makeRoom();
        }
        $this->entries[$key] = [$value, $this->now() + $lifeSeconds];
    }

    #[\Override]
    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        if ($this->get($key) !== null) {
            return false;
        }
        $this->put($key, '', $lifeSeconds);

        return true;
    }

    private function makeRoom(): void
    {
        if (count($this->entries) < $this->maxEntries) {
            return;
        }
        $now = $this->now();
        $this->entries = array_filter($this->entries, static fn(array $entry): bool => $entry[1] > $now);
        if (count($this->entries) >= $this->maxEntries) {
            throw new ZitadelStoreUnavailableException('The memory cache is full.');
        }
    }

    private function now(): int
    {
        return $this->clock?->now()->getTimestamp() ?? time();
    }
}
