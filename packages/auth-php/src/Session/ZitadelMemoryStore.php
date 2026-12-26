<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;

/**
 * A store and index for tests and development. It lives in one process.
 */
final class ZitadelMemoryStore implements ZitadelUserSessionStoreInterface, ZitadelSessionIndexInterface
{
    /** @var array<string, ZitadelUserSessionRecord> */
    private array $records = [];

    #[\Override]
    public function create(ZitadelUserSessionRecord $record): void
    {
        $this->records[$record->id->value] = $record;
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
        $this->records[$record->id->value] = $record;

        return true;
    }

    #[\Override]
    public function delete(ZitadelSessionId $id): void
    {
        unset($this->records[$id->value]);
    }

    #[\Override]
    public function deleteByUser(ZitadelUserId $id): void
    {
        $this->records = array_filter($this->records, static fn(ZitadelUserSessionRecord $r): bool => $r->userId->value !== $id->value);
    }

    #[\Override]
    public function deleteByServerSession(ZitadelServerSessionId $id): void
    {
        $this->records = array_filter($this->records, static fn(ZitadelUserSessionRecord $r): bool => $r->serverSessionId?->value !== $id->value);
    }
}
