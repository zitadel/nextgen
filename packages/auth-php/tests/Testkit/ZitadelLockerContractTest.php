<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Testkit\ZitadelLockerContract;

final class ZitadelLockerContractTest extends ZitadelLockerContract
{
    #[\Override]
    protected function createLocker(): ZitadelLockerInterface
    {
        return new ZitadelFileLocker();
    }
}
