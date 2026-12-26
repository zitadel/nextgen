<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Testkit\ZitadelSessionIndexContract;

final class ZitadelSessionIndexContractTest extends ZitadelSessionIndexContract
{
    #[\Override]
    protected function createIndex(): ZitadelUserSessionStoreInterface&ZitadelSessionIndexInterface
    {
        return new ZitadelMemoryStore();
    }
}
