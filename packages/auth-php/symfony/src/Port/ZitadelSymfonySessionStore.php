<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Port;

use Psr\Cache\CacheItemPoolInterface;
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;

/**
 * Keeps sessions in a cache pool of Symfony, and finds them for back-channel logout.
 *
 * Set `zitadel.session_store` to this class to keep sessions on the server. Use a cache that
 * all processes share and that does not drop entries before they expire.
 *
 * @internal
 */
final readonly class ZitadelSymfonySessionStore implements ZitadelUserSessionStoreInterface, ZitadelSessionIndexInterface
{
    private const int LEASE_SECONDS = 10;
    private const int WAIT_SECONDS = 5;

    public function __construct(
        private CacheItemPoolInterface $pool,
        private ZitadelLockerInterface $locker,
        private ?ClockInterface $clock = null,
    ) {}

    #[\Override]
    public function create(ZitadelUserSessionRecord $record): void
    {
        $key = $this->key('id', $record->id->value);
        $this->locked($key, fn() => $this->write($key, $record));
        $this->index($this->key('user', $record->userId->value), $record);
        if ($record->serverSessionId !== null) {
            $this->index($this->key('server', $record->serverSessionId->value), $record);
        }
    }

    #[\Override]
    public function read(ZitadelSessionId $id): ?ZitadelUserSessionRecord
    {
        $entry = $this->get($this->key('id', $id->value));
        $user = $entry['user'] ?? null;
        $data = $entry['data'] ?? null;
        $expires = $entry['expires'] ?? null;
        $server = $entry['server'] ?? null;
        if (!is_string($user) || !is_string($data) || !is_int($expires)) {
            return null;
        }

        return new ZitadelUserSessionRecord(
            $id,
            new ZitadelUserId($user),
            $data,
            $expires,
            is_string($server) ? new ZitadelServerSessionId($server) : null,
        );
    }

    #[\Override]
    public function updateIfPresent(ZitadelUserSessionRecord $record): bool
    {
        $key = $this->key('id', $record->id->value);

        return $this->locked($key, function () use ($key, $record): bool {
            if ($this->get($key) === []) {
                return false;
            }
            $this->write($key, $record);

            return true;
        });
    }

    #[\Override]
    public function delete(ZitadelSessionId $id): void
    {
        $key = $this->key('id', $id->value);
        $this->locked($key, fn() => $this->forget($key));
    }

    #[\Override]
    public function deleteByUser(ZitadelUserId $id): void
    {
        $this->deleteAll($this->key('user', $id->value));
    }

    #[\Override]
    public function deleteByServerSession(ZitadelServerSessionId $id): void
    {
        $this->deleteAll($this->key('server', $id->value));
    }

    private function deleteAll(string $index): void
    {
        $this->locked($index, function () use ($index): void {
            foreach (array_keys($this->get($index)) as $id) {
                $this->delete(new ZitadelSessionId((string) $id));
            }
            $this->forget($index);
        });
    }

    /** An index holds the end of every session, so that ended ones leave it. */
    private function index(string $index, ZitadelUserSessionRecord $record): void
    {
        $this->locked($index, function () use ($index, $record): void {
            $now = $this->now();
            $ids = array_filter($this->get($index), static fn(mixed $end): bool => is_int($end) && $end > $now);
            $ids[$record->id->value] = $record->expiresAt;
            $this->put($index, $ids, max([$record->expiresAt, ...array_values(array_filter($ids, is_int(...)))]) - $now);
        });
    }

    private function write(string $key, ZitadelUserSessionRecord $record): void
    {
        $this->put($key, [
            'user' => $record->userId->value,
            'data' => $record->data,
            'expires' => $record->expiresAt,
            'server' => $record->serverSessionId?->value,
        ], $record->expiresAt - $this->now());
    }

    private function key(string $kind, string $value): string
    {
        // A key of a pool must not hold characters such as `:`.
        return 'zitadel.session.' . $kind . '.' . hash('sha256', $value);
    }

    private function now(): int
    {
        return $this->clock?->now()->getTimestamp() ?? time();
    }

    /**
     * @template T
     * @param \Closure(): T $job
     * @return T
     */
    private function locked(string $key, \Closure $job): mixed
    {
        return $this->locker->withLock($key, self::LEASE_SECONDS, self::WAIT_SECONDS, $job);
    }

    /** @return array<array-key, mixed> */
    private function get(string $key): array
    {
        try {
            $item = $this->pool->getItem($key);
            $value = $item->isHit() ? $item->get() : null;
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }

        return is_array($value) ? $value : [];
    }

    /** @param array<array-key, mixed> $value */
    private function put(string $key, array $value, int $seconds): void
    {
        if ($seconds <= 0) {
            $this->forget($key);

            return;
        }
        try {
            $stored = $this->pool->save($this->pool->getItem($key)->set($value)->expiresAfter($seconds));
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
        if (!$stored) {
            throw ZitadelStoreUnavailableException::because(new \RuntimeException('The cache refused the session.'));
        }
    }

    private function forget(string $key): void
    {
        try {
            // An adapter of Symfony does not throw when its backend is down, it answers false.
            $remains = !$this->pool->deleteItem($key) || $this->pool->hasItem($key);
        } catch (\Exception $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
        if ($remains) {
            throw ZitadelStoreUnavailableException::because(new \RuntimeException('The cache kept the session.'));
        }
    }
}
