<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Internal\SystemClock;

/**
 * Keeps everything in the memory of one process. It is lost on restart.
 */
final class ZitadelMemoryTokenStore implements ZitadelTokenStoreInterface
{
    /** @var array<string, array{string, int|null}> */
    private array $entries = [];

    public function __construct(
        private readonly int $maxEntries = 10_000,
        private readonly ClockInterface $clock = new SystemClock(),
    ) {}

    #[\Override]
    public function get(string $key): ?string
    {
        [$value, $until] = $this->entries[$key] ?? [null, null];

        return $until !== null && $until <= $this->clock->now()->getTimestamp() ? null : $value;
    }

    #[\Override]
    public function put(string $key, string $value, ?int $lifeSeconds = null): void
    {
        unset($this->entries[$key]);
        while (count($this->entries) >= $this->maxEntries) {
            unset($this->entries[(string) array_key_first($this->entries)]);
        }
        $this->entries[$key] = [$value, $lifeSeconds === null ? null : $this->clock->now()->getTimestamp() + $lifeSeconds];
    }

    #[\Override]
    public function take(string $key): ?string
    {
        $value = $this->get($key);
        unset($this->entries[$key]);

        return $value;
    }
}
