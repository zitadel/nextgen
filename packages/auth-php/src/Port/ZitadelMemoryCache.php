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
 * expires: an entry is never dropped early, so a replay check fails closed. Keep `maxEntries` well
 * above the limit of one owner.
 */
final class ZitadelMemoryCache implements ZitadelCacheInterface
{
    /** @var array<array-key, array{string, int, ?string}> */
    private array $entries = [];

    /** @var array<string, array{keys: array<array-key, int>, soonest: int}> the keys of each owner */
    private array $owners = [];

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
            $this->delete($key);

            return null;
        }

        return $entry[0];
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        if (isset($this->entries[$key])) {
            $this->delete($key);
        } else {
            $this->makeRoom();
        }
        $this->entries[$key] = [$value, $this->now() + $lifeSeconds, null];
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

    #[\Override]
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        if ($this->get($key) !== null) {
            return ZitadelAddOutcome::Present;
        }
        if ($this->held($quota) >= $quota->limit) {
            return ZitadelAddOutcome::OverLimit;
        }
        $this->put($key, '', $lifeSeconds);
        $until = $this->now() + $lifeSeconds;
        $this->entries[$key] = ['', $until, $quota->owner];
        $owned = $this->owners[$quota->owner] ?? ['keys' => [], 'soonest' => $until];
        $owned['keys'][$key] = $until;
        $owned['soonest'] = min($owned['soonest'], $until);
        $this->owners[$quota->owner] = $owned;

        return ZitadelAddOutcome::Added;
    }

    /**
     * The unexpired keys of the owner. They are read one by one only when the limit is reached and
     * one of them can have expired.
     */
    private function held(ZitadelQuota $quota): int
    {
        $owned = $this->owners[$quota->owner] ?? null;
        if ($owned === null) {
            return 0;
        }
        $now = $this->now();
        if (count($owned['keys']) < $quota->limit || $owned['soonest'] > $now) {
            return count($owned['keys']);
        }
        foreach ($owned['keys'] as $key => $until) {
            if ($until <= $now) {
                $this->delete((string) $key);
            }
        }
        $left = $this->owners[$quota->owner] ?? null;
        if ($left === null || $left['keys'] === []) {
            return 0;
        }
        $this->owners[$quota->owner] = ['keys' => $left['keys'], 'soonest' => min($left['keys'])];

        return count($left['keys']);
    }

    /** Drops an entry, also from the keys of its owner. */
    private function delete(string $key): void
    {
        $owner = $this->entries[$key][2] ?? null;
        unset($this->entries[$key]);
        if ($owner === null || !isset($this->owners[$owner])) {
            return;
        }
        unset($this->owners[$owner]['keys'][$key]);
        if ($this->owners[$owner]['keys'] === []) {
            unset($this->owners[$owner]);
        }
    }

    private function makeRoom(): void
    {
        if (count($this->entries) < $this->maxEntries) {
            return;
        }
        $now = $this->now();
        foreach ($this->entries as $key => $entry) {
            if ($entry[1] <= $now) {
                $this->delete((string) $key);
            }
        }
        if (count($this->entries) >= $this->maxEntries) {
            throw new ZitadelStoreUnavailableException('The memory cache is full.');
        }
    }

    private function now(): int
    {
        return $this->clock?->now()->getTimestamp() ?? time();
    }
}
