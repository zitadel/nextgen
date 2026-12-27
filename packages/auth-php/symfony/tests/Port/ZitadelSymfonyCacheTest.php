<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Port;

use Symfony\Component\Cache\Adapter\ArrayAdapter;
use Symfony\Component\Lock\LockFactory;
use Symfony\Component\Lock\Store\InMemoryStore;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyCache;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyLocker;
use Zitadel\Auth\Testkit\ZitadelCacheContract;

final class ZitadelSymfonyCacheTest extends ZitadelCacheContract
{
    #[\Override]
    protected function createCache(): ZitadelCacheInterface
    {
        return new ZitadelSymfonyCache(new ArrayAdapter(), new ZitadelSymfonyLocker(new LockFactory(new InMemoryStore())));
    }
}
