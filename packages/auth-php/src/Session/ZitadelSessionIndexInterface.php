<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;

/**
 * Finds and deletes sessions for back-channel logout.
 */
interface ZitadelSessionIndexInterface
{
    public function deleteByUser(ZitadelUserId $id): void;

    public function deleteByServerSession(ZitadelServerSessionId $id): void;
}
