<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\SystemClock;

/**
 * A store and index for tests and development. It lives in one process.
 */
final class ZitadelMemoryStore implements ZitadelUserSessionStoreInterface, ZitadelSessionIndexInterface
{
    private const int MAX_PER_USER = 100;

    private const int MAX_RECORDS = 100000;

    /** @var array<string, ZitadelUserSessionRecord> */
    private array $records = [];

    /** @var array<string, array<string, string>> the session ids of each user, oldest first */
    private array $byUser = [];

    /** @var \SplMinHeap<array{int, string}> the expiry of each stored record, earliest first; stale entries are skipped */
    private readonly \SplMinHeap $expiries;

    public function __construct()
    {
        $this->expiries = new \SplMinHeap();
    }

    #[\Override]
    public function create(ZitadelUserSessionRecord $record): void
    {
        $this->remove($record->id->value);
        $this->purgeExpired();
        if (count($this->records) >= self::MAX_RECORDS) {
            throw new ZitadelStoreUnavailableException('The memory store is full.');
        }
        $sessions = $this->byUser[$record->userId->value] ?? [];
        if (count($sessions) >= self::MAX_PER_USER) {
            foreach ($sessions as $oldest) {
                $this->remove($oldest);

                break;
            }
        }
        $this->put($record);
    }

    #[\Override]
    public function read(ZitadelSessionId $id): ?ZitadelUserSessionRecord
    {
        return $this->records[$id->value] ?? null;
    }

    #[\Override]
    public function updateIfPresent(ZitadelUserSessionRecord $record): bool
    {
        if (!isset($this->records[$record->id->value])) {
            return false;
        }
        $this->put($record);

        return true;
    }

    #[\Override]
    public function delete(ZitadelSessionId $id): void
    {
        $this->remove($id->value);
    }

    #[\Override]
    public function deleteByUser(ZitadelUserId $id): void
    {
        foreach ($this->byUser[$id->value] ?? [] as $sessionId) {
            $this->remove($sessionId);
        }
    }

    #[\Override]
    public function deleteByServerSession(ZitadelServerSessionId $id): void
    {
        $matching = array_filter($this->records, static fn(ZitadelUserSessionRecord $r): bool => $r->serverSessionId?->value === $id->value);
        foreach ($matching as $record) {
            $this->remove($record->id->value);
        }
    }

    /** Stores the record. An update keeps the place of the record in the order of its user. */
    private function put(ZitadelUserSessionRecord $record): void
    {
        $id = $record->id->value;
        $userId = $record->userId->value;
        $previous = $this->records[$id] ?? null;
        if ($previous !== null && $previous->userId->value !== $userId) {
            $this->unlink($previous->userId->value, $id);
        }
        $this->records[$id] = $record;
        $this->byUser[$userId][$id] = $id;
        $this->expiries->insert([$record->expiresAt, $id]);
    }

    private function remove(string $id): void
    {
        if (!isset($this->records[$id])) {
            return;
        }
        $this->unlink($this->records[$id]->userId->value, $id);
        unset($this->records[$id]);
    }

    private function unlink(string $userId, string $id): void
    {
        unset($this->byUser[$userId][$id]);
        if (($this->byUser[$userId] ?? []) === []) {
            unset($this->byUser[$userId]);
        }
    }

    private function purgeExpired(): void
    {
        $now = new SystemClock()->now()->getTimestamp();
        while (!$this->expiries->isEmpty() && $this->expiries->top()[0] <= $now) {
            [, $id] = $this->expiries->extract();
            if (isset($this->records[$id]) && $this->records[$id]->expiresAt <= $now) {
                $this->remove($id);
            }
        }
    }
}
