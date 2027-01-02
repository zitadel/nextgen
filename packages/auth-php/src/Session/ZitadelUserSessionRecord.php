<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;

/**
 * The stored form of a session. The data is sealed, so the store never sees a token.
 */
final readonly class ZitadelUserSessionRecord
{
    /** @param int $expiresAt when the store may delete the record, in seconds */
    public function __construct(
        public ZitadelSessionId $id,
        public ZitadelUserId $userId,
        public string $data,
        public int $expiresAt,
        public ?ZitadelServerSessionId $serverSessionId = null,
    ) {}
}
