<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Port\ZitadelServices;

/**
 * Bounds the MCP sessions that were opened without a token. One record in the shared cache holds
 * them, and it changes under the lock, so the bound holds across the workers that share both.
 *
 * A session stops to count when it gets an owner, when it ends, and after it was idle.
 *
 * @internal
 */
final readonly class AnonymousSessions
{
    private const int LIMIT = 1000;
    private const int IDLE_SECONDS = 1800;
    private const int RECORD_SECONDS = 86_400;
    /** The room for a session that the server has not opened yet. */
    private const int PENDING_SECONDS = 60;
    private const int LOCK_SECONDS = 10;

    private string $name;

    public function __construct(private ZitadelServices $services, string $resource)
    {
        $this->name = 'zitadel:mcp:anonymous:' . hash('sha256', $resource);
    }

    /** Takes room for one more session. Null means that there is none. */
    public function reserve(): ?string
    {
        $id = 'p' . bin2hex(new \Random\Randomizer($this->services->random)->getBytes(16));

        return $this->change(function (array $open) use ($id): array {
            if (count($open) >= self::LIMIT) {
                $open = $this->pruned($open);
            }
            if (count($open) >= self::LIMIT) {
                return [null, $open];
            }
            $open[$id] = $this->now() + self::PENDING_SECONDS;

            return [$id, $open];
        });
    }

    /** Gives the room of a reservation to the session that was opened, or frees it. */
    public function settle(string $reservation, ?string $session): void
    {
        if ($session !== null) {
            $this->used($session);
        }
        $session = $session === null ? null : self::id($session);
        $this->change(function (array $open) use ($reservation, $session): array {
            unset($open[$reservation]);
            if ($session !== null) {
                $open[$session] = $this->now() + self::IDLE_SECONDS;
            }

            return [null, $open];
        });
    }

    public function used(string $session): void
    {
        $this->services->cache->put(self::live(self::id($session)), '1', self::IDLE_SECONDS);
    }

    /** Forgets a session that got an owner or ended. */
    public function forget(string $session): void
    {
        $session = self::id($session);
        $this->change(function (array $open) use ($session): array {
            unset($open[$session]);

            return [null, $open];
        });
    }

    /** Short, so that the record of all of them stays below the 64 KiB of a `TEXT` column. */
    private static function id(string $session): string
    {
        return substr(hash('sha256', $session), 0, 32);
    }

    private static function live(string $id): string
    {
        return 'zitadel:mcp:live:' . $id;
    }

    /**
     * Drops the idle ones. A session that was used since it was recorded stays.
     *
     * @param array<string, int> $open
     * @return array<string, int>
     */
    private function pruned(array $open): array
    {
        foreach ($open as $id => $until) {
            if ($until > $this->now()) {
                continue;
            }
            if ($this->services->cache->get(self::live($id)) === null) {
                unset($open[$id]);
            } else {
                $open[$id] = $this->now() + self::IDLE_SECONDS;
            }
        }

        return $open;
    }

    /** @param \Closure(array<string, int>): array{?string, array<string, int>} $change */
    private function change(\Closure $change): ?string
    {
        return $this->services->locker->withLock($this->name, self::LOCK_SECONDS, self::LOCK_SECONDS, function () use ($change): ?string {
            $open = [];
            foreach (Json::object($this->services->cache->get($this->name) ?? '{}') ?? [] as $id => $until) {
                if (is_int($until)) {
                    $open[$id] = $until;
                }
            }
            [$result, $open] = $change($open);
            $this->services->cache->put($this->name, Json::encode($open), self::RECORD_SECONDS);

            return $result;
        });
    }

    private function now(): int
    {
        return $this->services->clock->now()->getTimestamp();
    }
}
