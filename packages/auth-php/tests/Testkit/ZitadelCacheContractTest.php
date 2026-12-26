<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelCacheContract;

final class ZitadelCacheContractTest extends ZitadelCacheContract
{
    #[\Override]
    protected function createCache(): ZitadelCacheInterface
    {
        return new ZitadelMemoryCache();
    }
}
