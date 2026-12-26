<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Testkit\ZitadelUserSessionStoreContract;

final class ZitadelUserSessionStoreContractTest extends ZitadelUserSessionStoreContract
{
    #[\Override]
    protected function createStore(): ZitadelUserSessionStoreInterface
    {
        return new ZitadelMemoryStore();
    }
}
