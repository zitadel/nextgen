<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * A cache in the memory of one process.
 *
 * Under PHP-FPM it lives for one request only, so use a shared cache for replay protection.
 * When it is full, the value that was written first is dropped. A claim of `addIfAbsent` is never
 * dropped before it expires: a full cache refuses new claims, so a replay check fails closed.
 */
final class ZitadelMemoryCache implements ZitadelCacheInterface
{
    /** @var array<string, array{string, int, bool}> */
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
        unset($this->entries[$key]);
        if ($this->makeRoom()) {
            $this->entries[$key] = [$value, $this->now() + $lifeSeconds, false];
        }
    }

    #[\Override]
    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        if ($this->get($key) !== null || !$this->makeRoom()) {
            return false;
        }
        $this->entries[$key] = ['', $this->now() + $lifeSeconds, true];

        return true;
    }

    private function makeRoom(): bool
    {
        if (count($this->entries) < $this->maxEntries) {
            return true;
        }
        $now = $this->now();
        $this->entries = array_filter($this->entries, static fn(array $entry): bool => $entry[1] > $now);
        if (count($this->entries) < $this->maxEntries) {
            return true;
        }
        $oldest = array_find_key($this->entries, static fn(array $entry): bool => !$entry[2]);
        if ($oldest === null) {
            return false;
        }
        unset($this->entries[$oldest]);

        return true;
    }

    private function now(): int
    {
        return $this->clock?->now()->getTimestamp() ?? time();
    }
}
