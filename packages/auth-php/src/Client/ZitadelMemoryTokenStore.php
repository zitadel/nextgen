<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Internal\SystemClock;

/**
 * Keeps everything in the memory of one process. It is lost on restart. It keeps at most 100 records per user and
 * 100000 in total; when a limit is reached, the oldest record is dropped.
 */
final class ZitadelMemoryTokenStore implements ZitadelTokenStoreInterface
{
    private const int MAX_ENTRIES_PER_USER = 100;

    /** @var array<string, array{string, int|null, string|null}> */
    private array $entries = [];

    /** @var array<string, array<string, true>> */
    private array $byUser = [];

    public function __construct(
        private readonly int $maxEntries = 100_000,
        private readonly ClockInterface $clock = new SystemClock(),
    ) {}

    #[\Override]
    public function get(string $key): ?string
    {
        [$value, $until] = $this->entries[$key] ?? [null, null, null];
        if ($until !== null && $until <= $this->clock->now()->getTimestamp()) {
            $this->remove($key);

            return null;
        }

        return $value;
    }

    #[\Override]
    public function put(string $key, string $value, ?int $lifeSeconds = null): void
    {
        $this->insert(null, $key, $value, $lifeSeconds);
    }

    #[\Override]
    public function take(string $key): ?string
    {
        $value = $this->get($key);
        $this->remove($key);

        return $value;
    }

    /** @internal */
    public function putOwned(string $owner, string $key, string $value, ?int $lifeSeconds = null): void
    {
        $this->insert($owner, $key, $value, $lifeSeconds);
    }

    private function insert(?string $owner, string $key, string $value, ?int $lifeSeconds): void
    {
        $this->remove($key);
        if ($owner !== null && count($this->byUser[$owner] ?? []) >= self::MAX_ENTRIES_PER_USER) {
            $this->remove(array_key_first($this->byUser[$owner]));
        }
        while ($this->entries !== [] && count($this->entries) >= $this->maxEntries) {
            $this->remove(array_key_first($this->entries));
        }
        $until = $lifeSeconds === null ? null : $this->clock->now()->getTimestamp() + $lifeSeconds;
        $this->entries[$key] = [$value, $until, $owner];
        if ($owner !== null) {
            $this->byUser[$owner][$key] = true;
        }
    }

    private function remove(int|string $key): void
    {
        $owner = $this->entries[$key][2] ?? null;
        unset($this->entries[$key]);
        if ($owner === null) {
            return;
        }
        unset($this->byUser[$owner][$key]);
        if ($this->byUser[$owner] === []) {
            unset($this->byUser[$owner]);
        }
    }
}
