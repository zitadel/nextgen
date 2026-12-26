<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Mcp\ZitadelMemoryTokenStore;
use Zitadel\Auth\Mcp\ZitadelTokenStoreInterface;
use Zitadel\Auth\Testkit\ZitadelTokenStoreContract;

final class ZitadelTokenStoreContractTest extends ZitadelTokenStoreContract
{
    #[\Override]
    protected function createStore(): ZitadelTokenStoreInterface
    {
        return new ZitadelMemoryTokenStore();
    }
}
