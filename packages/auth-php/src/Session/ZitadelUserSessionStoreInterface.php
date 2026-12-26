<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Zitadel\Auth\Identifier\ZitadelSessionId;

/**
 * The own store of the developer. A failure throws `ZitadelStoreUnavailableException`.
 */
interface ZitadelUserSessionStoreInterface
{
    public function create(ZitadelUserSessionRecord $record): void;

    public function read(ZitadelSessionId $id): ?ZitadelUserSessionRecord;

    /** Never creates a deleted session again. False means that it is gone. */
    public function updateIfPresent(ZitadelUserSessionRecord $record): bool;

    public function delete(ZitadelSessionId $id): void;
}
