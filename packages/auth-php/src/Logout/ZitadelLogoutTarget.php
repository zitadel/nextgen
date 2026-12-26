<?php

declare(strict_types=1);

namespace Zitadel\Auth\Logout;

use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;

/**
 * The sessions that must end: one session of the server, or every session of a user.
 */
final readonly class ZitadelLogoutTarget
{
    /**
     * @throws ZitadelTokenInvalidException when it names neither
     */
    public function __construct(
        public ?ZitadelUserId $userId = null,
        public ?ZitadelServerSessionId $serverSessionId = null,
    ) {
        if ($userId === null && $serverSessionId === null) {
            throw new ZitadelTokenInvalidException('A logout names a user or a session.');
        }
    }

    /** The server session is narrower, so it wins when both are known. */
    public function end(ZitadelSessionIndexInterface $index): void
    {
        if ($this->serverSessionId !== null) {
            $index->deleteByServerSession($this->serverSessionId);
        } elseif ($this->userId !== null) {
            $index->deleteByUser($this->userId);
        }
    }
}
